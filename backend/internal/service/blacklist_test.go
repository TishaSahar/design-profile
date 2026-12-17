package service

import (
	"context"
	"testing"

	"design-profile/backend/internal/model"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fakeBlacklist map[model.BlacklistContact]bool

func (b fakeBlacklist) Add(_ context.Context, contacts []model.BlacklistContact) error {
	for _, c := range contacts {
		b[c] = true
	}
	return nil
}

func (b fakeBlacklist) Remove(_ context.Context, contacts []model.BlacklistContact) error {
	for _, c := range contacts {
		delete(b, c)
	}
	return nil
}

func (b fakeBlacklist) Find(_ context.Context, contacts []model.BlacklistContact) ([]model.BlacklistContact, error) {
	var found []model.BlacklistContact
	for _, c := range contacts {
		if b[c] {
			found = append(found, c)
		}
	}
	return found, nil
}

// savedRequestRepo holds one saved request and records whether another was created.
type savedRequestRepo struct {
	requestRepo
	saved   model.ProjectRequest
	created bool
}

func (r *savedRequestRepo) GetByID(context.Context, uuid.UUID) (*model.ProjectRequest, error) {
	req := r.saved
	return &req, nil
}

func (r *savedRequestRepo) Create(_ context.Context, req *model.ProjectRequest, _ []model.Attachment, _ []model.NewTask) (*model.ProjectRequest, error) {
	r.created = true
	return req, nil
}

func TestNormalizePhone(t *testing.T) {
	for in, want := range map[string]string{
		"+7 (900) 123-45-67": "79001234567",
		"8 900 123 45 67":    "79001234567",
		"900 123-45-67":      "79001234567",
		"007 900 1234567":    "79001234567",
		"+49 151 23456789":   "4915123456789",
		"+81 3 1234 5678":    "81312345678",
		"+82 10 123 4567":    "82101234567", // 11 digits from 8, but not a Russian number
		"123":                "",
		"":                   "",
	} {
		assert.Equal(t, want, normalizePhone(in), in)
	}
}

func TestBlacklistContacts_OldFreeTextContact(t *testing.T) {
	for contact, want := range map[string][]model.BlacklistContact{
		"Anna@Example.com":  {{Kind: "email", Value: "anna@example.com"}},
		"8 (900) 123-45-67": {{Kind: "phone", Value: "79001234567"}},
		"@anna1234567":      nil,
	} {
		assert.Equal(t, want, blacklistContacts(&model.ProjectRequest{Contact: contact}), contact)
	}
}

func TestBlacklist_RefusesSameEmailOrPhone(t *testing.T) {
	tests := []struct {
		name, email, phone string
		refused            bool
	}{
		{"same email in another case", "ANNA@example.com", "", true},
		{"new email, same phone spelled differently", "new@example.com", "8 900 123-45-67", true},
		{"other contacts", "new@example.com", "+7 900 765-43-21", false},
		{"other email, no phone", "new@example.com", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &savedRequestRepo{saved: model.ProjectRequest{Email: "anna@example.com", Phone: "+7 (900) 123-45-67"}}
			svc := NewRequestService(repo, fakeBlacklist{})
			req, err := svc.Blacklist(context.Background(), uuid.New())
			require.NoError(t, err)
			assert.Equal(t, map[string]bool{"email": true, "phone": true}, req.Blacklist)

			input := validRequest()
			input.Email, input.Phone = tt.email, tt.phone
			_, err = svc.Create(context.Background(), input)

			if tt.refused {
				assert.ErrorIs(t, err, ErrBlacklisted)
			} else {
				assert.NoError(t, err)
			}
			assert.Equal(t, !tt.refused, repo.created)
		})
	}
}

func TestUnblacklist_AcceptsRequestsAgain(t *testing.T) {
	repo := &savedRequestRepo{saved: model.ProjectRequest{Email: "anna@example.com"}}
	svc := NewRequestService(repo, fakeBlacklist{})
	_, err := svc.Blacklist(context.Background(), uuid.New())
	require.NoError(t, err)

	req, err := svc.Unblacklist(context.Background(), uuid.New())
	require.NoError(t, err)
	assert.Equal(t, map[string]bool{"email": false}, req.Blacklist)

	_, err = svc.Create(context.Background(), validRequest())
	assert.NoError(t, err)
}

func TestBlacklist_NoUsableContact(t *testing.T) {
	repo := &savedRequestRepo{saved: model.ProjectRequest{Contact: "@anna"}}
	_, err := NewRequestService(repo, fakeBlacklist{}).Blacklist(context.Background(), uuid.New())
	assert.ErrorIs(t, err, ErrNoContactsToBlacklist)
}
