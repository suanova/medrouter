package service

import (
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/suanova/medrouter/internal/common"
	"github.com/suanova/medrouter/internal/config"
	"github.com/suanova/medrouter/internal/model"
)

func TestIsCommercialLicense(t *testing.T) {
	cases := []struct {
		license string
		want    bool
	}{
		{"商业化授权", true},
		{"商业授权", true},
		{"Commercial", true},
		{"commercial license", true},
		{"Apache-2.0", false},
		{"MIT", false},
		{"", false},
		{"non-commercial", false},
		{"Non-Commercial", false},
		{"非商业授权", false},
		{"非商业化授权", false},
	}
	for _, tc := range cases {
		if got := IsCommercialLicense(tc.license); got != tc.want {
			t.Errorf("IsCommercialLicense(%q) = %v, want %v", tc.license, got, tc.want)
		}
	}
}

func TestLicenseInquiryCreateAndList(t *testing.T) {
	favoriteTestDB(t)
	svc := NewLicenseInquiryService(&config.Config{SystemName: "MedRouter"}, nil)

	inquiry, apiErr := svc.Create(LicenseInquiryInput{
		ResourceName: " dipath-2d-unet ",
		Publisher:    "Dipath",
		UserID:       7,
		Username:     "alice",
		Organization: "  西安某医院信息科  ",
		Contact:      "  alice@example.com ",
		Purpose:      "  用于院内病理辅助诊断试点  ",
	})
	if apiErr != nil {
		t.Fatalf("Create: %v", apiErr)
	}
	if inquiry.Name != "dipath-2d-unet" || inquiry.Publisher != "Dipath" {
		t.Fatalf("inquiry = %+v", inquiry)
	}
	if inquiry.Organization != "西安某医院信息科" || inquiry.Contact != "alice@example.com" ||
		inquiry.Purpose != "用于院内病理辅助诊断试点" {
		t.Fatalf("trimmed fields = %+v", inquiry)
	}
	if inquiry.Status != "new" {
		t.Fatalf("status = %q", inquiry.Status)
	}

	list, apiErr := svc.List(50, 0)
	if apiErr != nil {
		t.Fatalf("List: %v", apiErr)
	}
	if list.Total != 1 || len(list.Inquiries) != 1 || list.Inquiries[0].Contact != "alice@example.com" {
		t.Fatalf("list = %+v", list)
	}
	if list.HasMore {
		t.Fatal("HasMore should be false for one row")
	}

	page, apiErr := svc.List(1, 1)
	if apiErr != nil {
		t.Fatalf("List page: %v", apiErr)
	}
	if len(page.Inquiries) != 0 || page.Total != 1 || page.HasMore {
		t.Fatalf("page = %+v", page)
	}
}

func TestLicenseInquiryDatasetAndModelWithSameNameAreIndependent(t *testing.T) {
	favoriteTestDB(t)
	svc := NewLicenseInquiryService(&config.Config{}, nil)
	modelInput := LicenseInquiryInput{
		ResourceType: model.LicenseInquiryResourceModel,
		ResourceName: "shared-name",
		UserID:       7,
		Contact:      "alice@example.com",
		Purpose:      "模型试点",
	}
	if _, apiErr := svc.Create(modelInput); apiErr != nil {
		t.Fatalf("model Create: %v", apiErr)
	}
	datasetInput := modelInput
	datasetInput.ResourceType = model.LicenseInquiryResourceDataset
	datasetInput.Purpose = "数据集试点"
	inquiry, apiErr := svc.Create(datasetInput)
	if apiErr != nil {
		t.Fatalf("dataset Create: %v", apiErr)
	}
	if inquiry.ResourceType != model.LicenseInquiryResourceDataset || inquiry.Name != "shared-name" {
		t.Fatalf("dataset inquiry = %+v", inquiry)
	}
	// Repeating the dataset inquiry on the same day is still deduplicated.
	if _, apiErr := svc.Create(datasetInput); apiErr == nil || apiErr.Code != "INQUIRY_ALREADY_SUBMITTED" {
		t.Fatalf("duplicate dataset error = %v", apiErr)
	}
}

func TestLicenseInquiryValidation(t *testing.T) {
	favoriteTestDB(t)
	svc := NewLicenseInquiryService(&config.Config{}, nil)

	cases := []struct {
		name  string
		input LicenseInquiryInput
		code  string
	}{
		{
			name:  "missing contact",
			input: LicenseInquiryInput{ResourceName: "m", UserID: 1, Purpose: "use"},
			code:  "INVALID_CONTACT",
		},
		{
			name:  "missing purpose",
			input: LicenseInquiryInput{ResourceName: "m", UserID: 1, Contact: "a@b.c"},
			code:  "INVALID_PURPOSE",
		},
		{
			name:  "overlong organization",
			input: LicenseInquiryInput{ResourceName: "m", UserID: 1, Contact: "a@b.c", Purpose: "use", Organization: strings.Repeat("x", 201)},
			code:  "INVALID_REQUEST",
		},
	}
	for _, tc := range cases {
		_, apiErr := svc.Create(tc.input)
		if apiErr == nil {
			t.Errorf("%s: expected error", tc.name)
			continue
		}
		if apiErr.Code != tc.code {
			t.Errorf("%s: code = %q, want %q", tc.name, apiErr.Code, tc.code)
		}
	}

	var count int64
	if err := model.DB.Model(&model.LicenseInquiry{}).Count(&count).Error; err != nil {
		t.Fatalf("count: %v", err)
	}
	if count != 0 {
		t.Fatalf("invalid inquiries were stored: %d", count)
	}
}

func TestLicenseInquiryRejectsDuplicateWithinADay(t *testing.T) {
	favoriteTestDB(t)
	svc := NewLicenseInquiryService(&config.Config{}, nil)
	input := LicenseInquiryInput{
		ResourceName: "dipath-2d-unet",
		UserID:       9,
		Contact:      "alice@example.com",
		Purpose:      "试点",
	}
	if _, apiErr := svc.Create(input); apiErr != nil {
		t.Fatalf("first Create: %v", apiErr)
	}
	_, apiErr := svc.Create(input)
	if apiErr == nil || apiErr.Code != "INQUIRY_ALREADY_SUBMITTED" {
		t.Fatalf("duplicate error = %v", apiErr)
	}
	// Another model is a separate inquiry.
	input.ResourceName = "dayi-284b"
	if _, apiErr := svc.Create(input); apiErr != nil {
		t.Fatalf("other model Create: %v", apiErr)
	}
}

func TestLicenseInquiryRequiresEmailOrPhoneContact(t *testing.T) {
	favoriteTestDB(t)
	svc := NewLicenseInquiryService(&config.Config{}, nil)

	for _, contact := range []string{
		"abc", "12345", "WeChat: alice",
		"WeChat: alice13800138000", "not-an-email-13800138000@",
	} {
		_, apiErr := svc.Create(LicenseInquiryInput{
			ResourceName: "dipath-2d-unet",
			UserID:       11,
			Contact:      contact,
			Purpose:      "试点",
		})
		if apiErr == nil || apiErr.Code != "INVALID_CONTACT" {
			t.Errorf("contact %q: error = %v, want INVALID_CONTACT", contact, apiErr)
		}
	}

	// Mobile, landline and international numbers are accepted just like an
	// email address.
	for i, contact := range []string{"13800138000", "+86 10 6552 1234", "008613800138000"} {
		if _, apiErr := svc.Create(LicenseInquiryInput{
			ResourceName: fmt.Sprintf("model-%d", i),
			UserID:       11,
			Contact:      contact,
			Purpose:      "试点",
		}); apiErr != nil {
			t.Fatalf("phone contact %q rejected: %v", contact, apiErr)
		}
	}
}

func TestLicenseInquiryDuplicateCheckIsSerialized(t *testing.T) {
	favoriteTestDB(t)
	svc := NewLicenseInquiryService(&config.Config{}, nil)
	input := LicenseInquiryInput{
		ResourceName: "dipath-2d-unet",
		UserID:       12,
		Contact:      "alice@example.com",
		Purpose:      "试点",
	}

	var wg sync.WaitGroup
	results := make(chan *common.APIError, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := svc.Create(input)
			results <- err
		}()
	}
	wg.Wait()
	close(results)

	successes, duplicates := 0, 0
	for err := range results {
		switch {
		case err == nil:
			successes++
		case err.Code == "INQUIRY_ALREADY_SUBMITTED":
			duplicates++
		default:
			t.Fatalf("unexpected error: %v", err)
		}
	}
	if successes != 1 || duplicates != 1 {
		t.Fatalf("successes=%d duplicates=%d, want 1 and 1", successes, duplicates)
	}
	var count int64
	if err := model.DB.Model(&model.LicenseInquiry{}).Count(&count).Error; err != nil {
		t.Fatalf("count: %v", err)
	}
	if count != 1 {
		t.Fatalf("stored rows = %d, want 1", count)
	}
}
