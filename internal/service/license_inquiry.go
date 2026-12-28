package service

import (
	"errors"
	"fmt"
	"hash/fnv"
	"log"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"gorm.io/gorm"

	"github.com/suanova/medrouter/internal/common"
	"github.com/suanova/medrouter/internal/config"
	"github.com/suanova/medrouter/internal/model"
)

const (
	licenseInquiryOrgMax       = 200
	licenseInquiryContactMax   = 200
	licenseInquiryPurposeMax   = 2000
	licenseInquiryDefaultLimit = 50
	licenseInquiryMaxLimit     = 200
)

// IsCommercialLicense reports whether a catalogue licence value denotes a
// commercial licence. The catalogue stores publisher-declared values such as
// "商业化授权" or "Commercial", so the check is a substring match rather than
// an enum. Explicit negative labels such as "non-commercial" or "非商业授权"
// contain the positive substring and must be rejected first.
func IsCommercialLicense(license string) bool {
	value := strings.TrimSpace(license)
	if value == "" {
		return false
	}
	lower := strings.ToLower(value)
	if strings.Contains(value, "非商业") ||
		strings.Contains(lower, "non-commercial") ||
		strings.Contains(lower, "noncommercial") {
		return false
	}
	return strings.Contains(value, "商业") || strings.Contains(lower, "commercial")
}

var (
	errInquiryAlreadySubmitted = errors.New("inquiry already submitted")
	inquiryLocks               sync.Map
	inquiryPhoneAllowed        = regexp.MustCompile(`^[0-9+\-().\s]+$`)
	inquiryDigits              = regexp.MustCompile(`^[0-9]+$`)
	inquiryMainlandMobile      = regexp.MustCompile(`^1[3-9]\d{9}$`)
)

// LicenseInquiryService stores "申请授权 / 联系发布方" leads from commercial
// model and dataset detail pages, optionally forwarding them to an operator
// mailbox.
type LicenseInquiryService struct {
	cfg   *config.Config
	email *EmailService
}

func NewLicenseInquiryService(cfg *config.Config, email *EmailService) *LicenseInquiryService {
	return &LicenseInquiryService{cfg: cfg, email: email}
}

// LicenseInquiryDTO is the wire shape of one lead. Contact details only go to
// the submitter and administrators.
type LicenseInquiryDTO struct {
	ID           int64  `json:"id"`
	ResourceType string `json:"resource_type"`
	Name         string `json:"name"`
	Publisher    string `json:"publisher"`
	UserID       int64  `json:"user_id"`
	Username     string `json:"username"`
	Organization string `json:"organization"`
	Contact      string `json:"contact"`
	Purpose      string `json:"purpose"`
	Status       string `json:"status"`
	CreatedAt    string `json:"created_at"`
}

type LicenseInquiryListDTO struct {
	Total     int                 `json:"total"`
	Inquiries []LicenseInquiryDTO `json:"inquiries"`
	Limit     int                 `json:"limit"`
	Offset    int                 `json:"offset"`
	HasMore   bool                `json:"has_more"`
}

// LicenseInquiryInput carries the fields a signed-in user submits.
type LicenseInquiryInput struct {
	ResourceType string
	ResourceName string
	Publisher    string
	UserID       int64
	Username     string
	Organization string
	Contact      string
	Purpose      string
}

// Create stores one inquiry and forwards it when a notification mailbox is
// configured. Validation errors are returned as 200/business errors, matching
// the rest of the API.
func (s *LicenseInquiryService) Create(input LicenseInquiryInput) (*LicenseInquiryDTO, *common.APIError) {
	resourceType := strings.TrimSpace(input.ResourceType)
	if resourceType == "" {
		resourceType = model.LicenseInquiryResourceModel
	}
	if resourceType != model.LicenseInquiryResourceModel && resourceType != model.LicenseInquiryResourceDataset {
		return nil, common.NewAPIError("INVALID_REQUEST", "Unsupported resource type")
	}
	resourceName := strings.TrimSpace(input.ResourceName)
	if resourceName == "" {
		return nil, common.NewAPIError("INVALID_REQUEST", "Name is required")
	}
	organization := strings.TrimSpace(input.Organization)
	contact := strings.TrimSpace(input.Contact)
	purpose := strings.TrimSpace(input.Purpose)
	if apiErr := validateInquiryField(organization, licenseInquiryOrgMax, "Organization"); apiErr != nil {
		return nil, apiErr
	}
	if apiErr := validateInquiryContact(contact); apiErr != nil {
		return nil, apiErr
	}
	if apiErr := validateInquiryRequired(purpose, licenseInquiryPurposeMax, "INVALID_PURPOSE", "Intended use"); apiErr != nil {
		return nil, apiErr
	}
	row := model.LicenseInquiry{
		ResourceType: resourceType,
		ResourceName: resourceName,
		Publisher:    strings.TrimSpace(input.Publisher),
		UserID:       input.UserID,
		Username:     input.Username,
		Organization: organization,
		Contact:      contact,
		Purpose:      purpose,
		Status:       model.LicenseInquiryStatusNew,
	}

	// One open lead per user and catalogue entry per day keeps a signed-in
	// account from flooding the operator queue. The check and insert run under
	// a per-key lock: an in-process mutex for one server plus a PostgreSQL
	// advisory lock for replicas sharing a database. The resource type is part
	// of the key so a model and a dataset sharing a name are independent.
	lockKey := fmt.Sprintf("%s:%d:%s", resourceType, input.UserID, resourceName)
	lock, _ := inquiryLocks.LoadOrStore(lockKey, &sync.Mutex{})
	mutex := lock.(*sync.Mutex)
	mutex.Lock()
	defer mutex.Unlock()

	err := model.DB.Transaction(func(tx *gorm.DB) error {
		if tx.Dialector.Name() == "postgres" {
			if err := tx.Exec("SELECT pg_advisory_xact_lock(?)", inquiryAdvisoryKey(lockKey)).Error; err != nil {
				return err
			}
		}
		var recent int64
		if err := tx.Model(&model.LicenseInquiry{}).
			Where("resource_type = ? AND user_id = ? AND model_name = ? AND created_at > ?", resourceType, input.UserID, resourceName, time.Now().UTC().Add(-24*time.Hour)).
			Count(&recent).Error; err != nil {
			return err
		}
		if recent > 0 {
			return errInquiryAlreadySubmitted
		}
		return tx.Create(&row).Error
	})
	if errors.Is(err, errInquiryAlreadySubmitted) {
		return nil, common.NewAPIError("INQUIRY_ALREADY_SUBMITTED", "You have already submitted an inquiry for this item recently.")
	}
	if err != nil {
		log.Printf("ERROR license inquiry: store failed: %v", err)
		return nil, common.NewAPIError("INTERNAL_ERROR", "Could not save the request")
	}
	// Contact details stay out of diagnostic logs: only administrators may
	// read them through the inquiry API.
	log.Printf("license inquiry: id=%d type=%s name=%s publisher=%q user=%d",
		row.ID, row.ResourceType, row.ResourceName, row.Publisher, row.UserID)
	s.notify(row)

	dto := licenseInquiryToDTO(row)
	return &dto, nil
}

// List returns the newest inquiries for administrators.
func (s *LicenseInquiryService) List(limit, offset int) (*LicenseInquiryListDTO, *common.APIError) {
	if limit <= 0 {
		limit = licenseInquiryDefaultLimit
	}
	if limit > licenseInquiryMaxLimit {
		limit = licenseInquiryMaxLimit
	}
	if offset < 0 {
		offset = 0
	}

	var total int64
	if err := model.DB.Model(&model.LicenseInquiry{}).Count(&total).Error; err != nil {
		log.Printf("ERROR license inquiry: count failed: %v", err)
		return nil, common.NewAPIError("INTERNAL_ERROR", "Could not load inquiries")
	}
	var rows []model.LicenseInquiry
	if err := model.DB.Order("created_at DESC, id DESC").Limit(limit).Offset(offset).Find(&rows).Error; err != nil {
		log.Printf("ERROR license inquiry: list failed: %v", err)
		return nil, common.NewAPIError("INTERNAL_ERROR", "Could not load inquiries")
	}
	out := make([]LicenseInquiryDTO, 0, len(rows))
	for _, row := range rows {
		out = append(out, licenseInquiryToDTO(row))
	}
	return &LicenseInquiryListDTO{
		Total:     int(total),
		Inquiries: out,
		Limit:     limit,
		Offset:    offset,
		HasMore:   offset+len(out) < int(total),
	}, nil
}

// notify sends the lead to the configured mailbox without blocking the
// request. A missing SMTP setup is already the operator's choice; the stored
// row and the log line above remain the source of truth.
func (s *LicenseInquiryService) notify(row model.LicenseInquiry) {
	if s == nil || s.cfg == nil || s.email == nil || s.cfg.LicenseInquiryNotifyEmail == "" {
		return
	}
	to := s.cfg.LicenseInquiryNotifyEmail
	if s.cfg.EmailDebugMode {
		log.Printf("WARN [email-debug] licence inquiry notification suppressed to=%s inquiry=%d type=%s name=%s", to, row.ID, row.ResourceType, row.ResourceName)
		return
	}
	resourceLabel := "model"
	if row.ResourceType == model.LicenseInquiryResourceDataset {
		resourceLabel = "dataset"
	}
	subject := fmt.Sprintf("[%s] Commercial licence inquiry (%s): %s", s.cfg.SystemName, resourceLabel, row.ResourceName)
	body := fmt.Sprintf(
		"A user requested a commercial licence for a %s listed on %s.\n\n"+
			"%s: %s\nPublisher: %s\nOrganization: %s\nContact: %s\nIntended use:\n%s\n\n"+
			"Submitted by: %s (user id %d)\nInquiry id: %d\nTime: %s\n",
		resourceLabel, s.cfg.SystemName, strings.ToUpper(resourceLabel[:1])+resourceLabel[1:],
		row.ResourceName, row.Publisher, row.Organization, row.Contact,
		row.Purpose, row.Username, row.UserID, row.ID, row.CreatedAt.UTC().Format(time.RFC3339),
	)
	go func() {
		if err := s.email.Send(to, subject, body); err != nil {
			log.Printf("WARN license inquiry: notify email failed: %v", err)
		}
	}()
}

func validateInquiryContact(contact string) *common.APIError {
	if apiErr := validateInquiryRequired(contact, licenseInquiryContactMax, "INVALID_CONTACT", "Contact"); apiErr != nil {
		return apiErr
	}
	if common.ValidateEmail(contact) == nil || isValidInquiryPhone(contact) {
		return nil
	}
	return common.NewAPIError("INVALID_CONTACT", "Contact must be a valid email address or phone number")
}

// isValidInquiryPhone is the inquiry-specific phone check. Unlike the SMS
// destination validator in common it accepts landlines (for example
// "+86 10 6552 1234"), and it rejects unsupported characters instead of
// stripping them so "WeChat: alice13800138000" cannot pass as a phone number.
func isValidInquiryPhone(raw string) bool {
	value := strings.TrimSpace(raw)
	if value == "" || !inquiryPhoneAllowed.MatchString(value) {
		return false
	}
	compact := strings.NewReplacer(" ", "", "-", "", "(", "", ")", "", ".", "").Replace(value)
	if compact == "" {
		return false
	}
	if strings.HasPrefix(compact, "00") {
		compact = "+" + compact[2:]
	}
	if strings.HasPrefix(compact, "+") {
		digits := compact[1:]
		if !inquiryDigits.MatchString(digits) {
			return false
		}
		if strings.HasPrefix(digits, "86") {
			national := digits[2:]
			return len(national) >= 9 && len(national) <= 12
		}
		return len(digits) >= 8 && len(digits) <= 15 && digits[0] != '0'
	}
	if !inquiryDigits.MatchString(compact) {
		return false
	}
	if inquiryMainlandMobile.MatchString(compact) {
		return true
	}
	if strings.HasPrefix(compact, "86") && len(compact) == 13 && inquiryMainlandMobile.MatchString(compact[2:]) {
		return true
	}
	// Domestic landline: area code starting with 0 plus a 7-8 digit number.
	return strings.HasPrefix(compact, "0") && len(compact) >= 10 && len(compact) <= 12
}

func inquiryAdvisoryKey(key string) int64 {
	h := fnv.New64a()
	_, _ = h.Write([]byte(key))
	return int64(h.Sum64())
}

func validateInquiryField(value string, max int, label string) *common.APIError {
	if utf8.RuneCountInString(value) > max {
		return common.NewAPIError("INVALID_REQUEST", label+" is too long")
	}
	return nil
}

func validateInquiryRequired(value string, max int, code, label string) *common.APIError {
	if value == "" {
		return common.NewAPIError(code, label+" is required")
	}
	if utf8.RuneCountInString(value) > max {
		return common.NewAPIError(code, label+" is too long")
	}
	return nil
}

func licenseInquiryToDTO(row model.LicenseInquiry) LicenseInquiryDTO {
	return LicenseInquiryDTO{
		ID:           row.ID,
		ResourceType: row.ResourceType,
		Name:         row.ResourceName,
		Publisher:    row.Publisher,
		UserID:       row.UserID,
		Username:     row.Username,
		Organization: row.Organization,
		Contact:      row.Contact,
		Purpose:      row.Purpose,
		Status:       row.Status,
		CreatedAt:    row.CreatedAt.UTC().Format(time.RFC3339),
	}
}
