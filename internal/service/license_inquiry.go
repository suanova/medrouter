package service

import (
	"fmt"
	"log"
	"strings"
	"time"
	"unicode/utf8"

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
// an enum.
func IsCommercialLicense(license string) bool {
	value := strings.TrimSpace(license)
	if value == "" {
		return false
	}
	return strings.Contains(value, "商业") || strings.Contains(strings.ToLower(value), "commercial")
}

// LicenseInquiryService stores "申请授权 / 联系发布方" leads from commercial
// model detail pages, optionally forwarding them to an operator mailbox.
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
	ModelName    string `json:"model"`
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
	ModelName    string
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
	modelName := strings.TrimSpace(input.ModelName)
	if modelName == "" {
		return nil, common.NewAPIError("INVALID_REQUEST", "Model name is required")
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
	// One open lead per user and model per day keeps a signed-in account from
	// flooding the notification mailbox; the submitter already has the
	// confirmation and can be contacted through the contact left the first time.
	var recent int64
	if err := model.DB.Model(&model.LicenseInquiry{}).
		Where("user_id = ? AND model_name = ? AND created_at > ?", input.UserID, modelName, time.Now().UTC().Add(-24*time.Hour)).
		Count(&recent).Error; err != nil {
		log.Printf("ERROR license inquiry: duplicate check failed: %v", err)
		return nil, common.NewAPIError("INTERNAL_ERROR", "Could not save the request")
	}
	if recent > 0 {
		return nil, common.NewAPIError("INQUIRY_ALREADY_SUBMITTED", "You have already submitted an inquiry for this model recently; we will contact you through the details you left")
	}

	row := model.LicenseInquiry{
		ModelName:    modelName,
		Publisher:    strings.TrimSpace(input.Publisher),
		UserID:       input.UserID,
		Username:     input.Username,
		Organization: organization,
		Contact:      contact,
		Purpose:      purpose,
		Status:       model.LicenseInquiryStatusNew,
	}
	if err := model.DB.Create(&row).Error; err != nil {
		log.Printf("ERROR license inquiry: store failed: %v", err)
		return nil, common.NewAPIError("INTERNAL_ERROR", "Could not save the request")
	}
	log.Printf("license inquiry: id=%d model=%s publisher=%q user=%d contact=%q",
		row.ID, row.ModelName, row.Publisher, row.UserID, row.Contact)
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
	subject := fmt.Sprintf("[%s] Commercial licence inquiry: %s", s.cfg.SystemName, row.ModelName)
	body := fmt.Sprintf(
		"A user requested a commercial licence for a model listed on %s.\n\n"+
			"Model: %s\nPublisher: %s\nOrganization: %s\nContact: %s\nIntended use:\n%s\n\n"+
			"Submitted by: %s (user id %d)\nInquiry id: %d\nTime: %s\n",
		s.cfg.SystemName, row.ModelName, row.Publisher, row.Organization, row.Contact,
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
	if common.ValidateEmail(contact) == nil || common.ValidatePhone(contact) == nil {
		return nil
	}
	return common.NewAPIError("INVALID_CONTACT", "Contact must be a valid email address or phone number")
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
		ModelName:    row.ModelName,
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
