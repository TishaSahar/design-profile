package service

import (
	"context"
	"fmt"
	"net/mail"
	"strings"
	"time"

	"design-profile/backend/internal/model"

	"github.com/google/uuid"
)

const (
	maxPhotoAttachments = 10
	maxAttachmentSize   = 20 * 1024 * 1024 // 20 MB per file
	maxContactLength    = 255

	contactMethodEmail    = "email"
	contactMethodPhone    = "phone"
	contactMethodTelegram = "telegram"
)

type requestRepo interface {
	Create(ctx context.Context, req *model.ProjectRequest, attachments []model.Attachment, tasks []model.NewTask) (*model.ProjectRequest, error)
	List(ctx context.Context) ([]model.ProjectRequest, error)
	GetByID(ctx context.Context, id uuid.UUID) (*model.ProjectRequest, error)
	GetAttachmentData(ctx context.Context, attachmentID uuid.UUID) ([]byte, string, error)
}

type RequestService struct {
	repo      requestRepo
	blacklist blacklistRepo
	// notify: whether a new request queues an email to the admins (they are
	// set in notifications.yaml); onQueued wakes the task worker to send it now.
	notify   bool
	onQueued func()
}

func NewRequestService(repo requestRepo, blacklist blacklistRepo) *RequestService {
	return &RequestService{repo: repo, blacklist: blacklist}
}

// NotifyAdmins makes every new request queue a TaskNewOrderNotification;
// onQueued, if set, is called after such a request is saved.
func (s *RequestService) NotifyAdmins(onQueued func()) {
	s.notify = true
	s.onQueued = onQueued
}

type CreateRequestInput struct {
	FirstName        string
	LastName         string
	Email            string
	Phone            string
	Telegram         string
	PreferredContact string
	Description      string
	Consented        bool
	Attachments      []AttachmentInput
}

type AttachmentInput struct {
	Data        []byte
	ContentType string
	Filename    string
}

// Create validates and stores a new project request with attachments.
// It returns ErrBlacklisted if the client's e-mail or phone is blacklisted.
func (s *RequestService) Create(ctx context.Context, input CreateRequestInput) (*model.ProjectRequest, error) {
	if !input.Consented {
		return nil, fmt.Errorf("consent to personal data processing is required")
	}
	if input.FirstName == "" || input.LastName == "" {
		return nil, fmt.Errorf("first and last name are required")
	}
	if err := normalizeContacts(&input); err != nil {
		return nil, err
	}
	if input.Description == "" {
		return nil, fmt.Errorf("project description is required")
	}

	if err := validateAttachments(input.Attachments); err != nil {
		return nil, err
	}

	// The ID is chosen here so the notification can name the request before it is saved.
	request := &model.ProjectRequest{
		ID:               uuid.New(),
		FirstName:        input.FirstName,
		LastName:         input.LastName,
		Email:            input.Email,
		Phone:            input.Phone,
		Telegram:         input.Telegram,
		PreferredContact: input.PreferredContact,
		Description:      input.Description,
		Consented:        input.Consented,
	}
	if err := s.checkBlacklist(ctx, request); err != nil {
		return nil, err
	}
	attachments := make([]model.Attachment, 0, len(input.Attachments))
	for _, a := range input.Attachments {
		attachments = append(attachments, model.Attachment{Data: a.Data, ContentType: a.ContentType, Filename: a.Filename})
	}
	var tasks []model.NewTask
	if s.notify {
		tasks = append(tasks, model.NewTask{
			Type: model.TaskNewOrderNotification,
			Body: model.NewOrderNotification{
				RequestID:        request.ID,
				FirstName:        request.FirstName,
				LastName:         request.LastName,
				Email:            request.Email,
				Phone:            request.Phone,
				Telegram:         request.Telegram,
				PreferredContact: request.PreferredContact,
				Description:      request.Description,
				Attachments:      len(attachments),
				SubmittedAt:      time.Now().UTC(),
			},
		})
	}

	req, err := s.repo.Create(ctx, request, attachments, tasks)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}
	if len(tasks) > 0 && s.onQueued != nil {
		s.onQueued()
	}
	return req, nil
}

func (s *RequestService) List(ctx context.Context) ([]model.ProjectRequest, error) {
	requests, err := s.repo.List(ctx)
	if err != nil {
		return nil, err
	}
	if err := s.markBlacklisted(ctx, requests); err != nil {
		return nil, err
	}
	return requests, nil
}

func (s *RequestService) GetByID(ctx context.Context, id uuid.UUID) (*model.ProjectRequest, error) {
	req, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	marked := []model.ProjectRequest{*req}
	if err := s.markBlacklisted(ctx, marked); err != nil {
		return nil, err
	}
	return &marked[0], nil
}

// GetAttachmentData returns binary data for a request attachment.
func (s *RequestService) GetAttachmentData(ctx context.Context, attachmentID uuid.UUID) ([]byte, string, error) {
	return s.repo.GetAttachmentData(ctx, attachmentID)
}

// normalizeContacts trims the contact fields, validates them and resolves the
// preferred contact method, which defaults to e-mail when none was chosen.
func normalizeContacts(input *CreateRequestInput) error {
	input.Email = strings.TrimSpace(input.Email)
	input.Phone = strings.TrimSpace(input.Phone)
	input.Telegram = strings.TrimSpace(input.Telegram)
	input.PreferredContact = strings.TrimSpace(input.PreferredContact)

	if input.Email == "" {
		return fmt.Errorf("email is required")
	}
	// ParseAddress also accepts "Name <a@b.c>", so compare the parsed address.
	if addr, err := mail.ParseAddress(input.Email); err != nil || addr.Address != input.Email {
		return fmt.Errorf("email address is invalid")
	}

	methods := map[string]string{
		contactMethodEmail:    input.Email,
		contactMethodPhone:    input.Phone,
		contactMethodTelegram: input.Telegram,
	}
	for _, value := range methods {
		if len(value) > maxContactLength {
			return fmt.Errorf("contact details must not exceed %d characters", maxContactLength)
		}
	}

	if input.PreferredContact == "" {
		input.PreferredContact = contactMethodEmail
		return nil
	}
	value, known := methods[input.PreferredContact]
	if !known {
		return fmt.Errorf("unknown preferred contact method: %s", input.PreferredContact)
	}
	if value == "" {
		return fmt.Errorf("preferred contact method must be filled in")
	}
	return nil
}

func validateAttachments(attachments []AttachmentInput) error {
	hasPDF := false
	photoCount := 0

	for _, a := range attachments {
		if len(a.Data) > maxAttachmentSize {
			return fmt.Errorf("file %s exceeds the 20 MB size limit", a.Filename)
		}
		switch a.ContentType {
		case "application/pdf":
			hasPDF = true
		case "image/jpeg", "image/png", "image/webp", "image/gif":
			photoCount++
		default:
			return fmt.Errorf("unsupported file type: %s (allowed: JPEG, PNG, WEBP, GIF, PDF)", a.ContentType)
		}
	}

	if hasPDF && photoCount > 0 {
		return fmt.Errorf("you may attach either up to 10 photos or a single PDF, not both")
	}
	if hasPDF && len(attachments) > 1 {
		return fmt.Errorf("only one PDF file is allowed")
	}
	if photoCount > maxPhotoAttachments {
		return fmt.Errorf("maximum %d photos allowed", maxPhotoAttachments)
	}
	return nil
}
