package service

import (
	"context"
	"errors"
	"fmt"
	"net/mail"
	"strings"

	"design-profile/backend/internal/model"

	"github.com/google/uuid"
)

var (
	// ErrBlacklisted is returned for a new request whose e-mail or phone is blacklisted.
	ErrBlacklisted = errors.New("requests from these contacts are not accepted")
	// ErrNoContactsToBlacklist is returned for a request without a usable e-mail or phone.
	ErrNoContactsToBlacklist = errors.New("the request has no e-mail or phone number to blacklist")
)

// minPhoneDigits: anything shorter is not a full phone number, and blacklisting
// it could block unrelated people.
const minPhoneDigits = 7

type blacklistRepo interface {
	Add(ctx context.Context, contacts []model.BlacklistContact) error
	Remove(ctx context.Context, contacts []model.BlacklistContact) error
	Find(ctx context.Context, contacts []model.BlacklistContact) ([]model.BlacklistContact, error)
}

// Blacklist stops the owner of the request's e-mail and phone from submitting
// new requests and returns the request with its updated blacklist state.
func (s *RequestService) Blacklist(ctx context.Context, id uuid.UUID) (*model.ProjectRequest, error) {
	return s.changeBlacklist(ctx, id, s.blacklist.Add)
}

// Unblacklist takes the request's e-mail and phone off the blacklist.
func (s *RequestService) Unblacklist(ctx context.Context, id uuid.UUID) (*model.ProjectRequest, error) {
	return s.changeBlacklist(ctx, id, s.blacklist.Remove)
}

func (s *RequestService) changeBlacklist(ctx context.Context, id uuid.UUID, change func(context.Context, []model.BlacklistContact) error) (*model.ProjectRequest, error) {
	req, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	contacts := blacklistContacts(req)
	if len(contacts) == 0 {
		return nil, ErrNoContactsToBlacklist
	}
	if err := change(ctx, contacts); err != nil {
		return nil, err
	}
	return s.GetByID(ctx, id)
}

// checkBlacklist returns ErrBlacklisted if any contact of the request is blacklisted.
func (s *RequestService) checkBlacklist(ctx context.Context, req *model.ProjectRequest) error {
	found, err := s.blacklist.Find(ctx, blacklistContacts(req))
	if err != nil {
		return fmt.Errorf("check blacklist: %w", err)
	}
	if len(found) > 0 {
		return ErrBlacklisted
	}
	return nil
}

// markBlacklisted fills Blacklist of every request.
func (s *RequestService) markBlacklisted(ctx context.Context, requests []model.ProjectRequest) error {
	contacts := make([][]model.BlacklistContact, len(requests))
	var all []model.BlacklistContact
	for i := range requests {
		contacts[i] = blacklistContacts(&requests[i])
		all = append(all, contacts[i]...)
	}
	if len(all) == 0 {
		return nil
	}
	found, err := s.blacklist.Find(ctx, all)
	if err != nil {
		return err
	}
	listed := make(map[model.BlacklistContact]bool, len(found))
	for _, c := range found {
		listed[c] = true
	}
	for i := range requests {
		requests[i].Blacklist = make(map[string]bool, len(contacts[i]))
		for _, c := range contacts[i] {
			requests[i].Blacklist[c.Kind] = listed[c]
		}
	}
	return nil
}

// blacklistContacts returns the normalized e-mail and phone of a request,
// leaving out what is missing or unusable.
func blacklistContacts(req *model.ProjectRequest) []model.BlacklistContact {
	email, phone := req.Email, req.Phone
	if email == "" && phone == "" {
		// Old requests have one free-text contact: take it only if it is clearly
		// an e-mail or a phone number, not e.g. a Telegram name with digits.
		contact := strings.TrimSpace(req.Contact)
		if addr, err := mail.ParseAddress(contact); err == nil && addr.Address == contact {
			email = contact
		} else if strings.Trim(contact, "+0123456789 ()-.") == "" {
			phone = contact
		}
	}

	var contacts []model.BlacklistContact
	if email = strings.ToLower(strings.TrimSpace(email)); email != "" {
		contacts = append(contacts, model.BlacklistContact{Kind: contactMethodEmail, Value: email})
	}
	if phone = normalizePhone(phone); phone != "" {
		contacts = append(contacts, model.BlacklistContact{Kind: contactMethodPhone, Value: phone})
	}
	return contacts
}

// normalizePhone reduces a phone number to its digits with the country code, so
// that "8 (900) 123-45-67", "+7 900 1234567" and "900 123 45 67" are the same
// number. It returns "" for what is too short to be a phone number.
func normalizePhone(phone string) string {
	digits := strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, phone)

	international := strings.HasPrefix(strings.TrimSpace(phone), "+")
	switch {
	case international:
		// The country code is already there.
	case strings.HasPrefix(digits, "00"):
		digits = digits[2:]
	case len(digits) == 11 && digits[0] == '8':
		digits = "7" + digits[1:]
	case len(digits) == 10 && digits[0] == '9':
		digits = "7" + digits
	}
	if len(digits) < minPhoneDigits {
		return ""
	}
	return digits
}
