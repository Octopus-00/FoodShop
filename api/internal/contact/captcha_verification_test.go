package contact

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"foodshop/api/internal/contactcaptcha"
	"foodshop/api/internal/ratelimit"
)

func TestContactRejectsMissingOrMalformedCaptchaWithoutVerification(t *testing.T) {
	for _, test := range []struct {
		name   string
		mutate func(map[string]any)
	}{
		{"missing ID", func(payload map[string]any) { delete(payload, "captcha_id") }},
		{"missing answer", func(payload map[string]any) { delete(payload, "captcha_answer") }},
		{"malformed ID", func(payload map[string]any) { payload["captcha_id"] = "not/base64" }},
		{"short answer", func(payload map[string]any) { payload["captcha_answer"] = "2A7KQ" }},
		{"forbidden answer", func(payload map[string]any) { payload["captcha_answer"] = "2A7KQO" }},
		{"interior space", func(payload map[string]any) { payload["captcha_answer"] = "2A7 QZ" }},
		{"unknown field", func(payload map[string]any) { payload["unexpected"] = true }},
	} {
		t.Run(test.name, func(t *testing.T) {
			manager := &captchaManagerStub{verification: contactcaptcha.VerificationValid}
			sender := &senderStub{}
			handler := NewHandler(sender).WithCaptcha(manager, nil, nil)
			response := request(t, handler, mutateContactJSON(t, test.mutate), "application/json", "192.0.2.1:1234")
			if response.Code != http.StatusBadRequest || contactErrorCode(t, response) != "invalid_request" || manager.verifyCalls != 0 || sender.calls != 0 {
				t.Fatalf("status=%d verify=%d smtp=%d body=%q", response.Code, manager.verifyCalls, sender.calls, response.Body.String())
			}
		})
	}
}

func TestInvalidBusinessFormDoesNotConsumeValidCaptcha(t *testing.T) {
	manager := mustContactCaptchaManager(t)
	challenge := mustContactChallenge(t, manager)
	sender := &senderStub{}
	handler := NewHandler(sender).WithCaptcha(manager, nil, nil)
	invalidForm := strings.Replace(validJSONFor(challenge.ID, challenge.Code), `"last_name":"Dupont"`, `"last_name":""`, 1)

	invalid := request(t, handler, invalidForm, "application/json", "192.0.2.1:1234")
	if invalid.Code != http.StatusBadRequest || contactErrorCode(t, invalid) != "invalid_request" || sender.calls != 0 {
		t.Fatalf("invalid status=%d smtp=%d body=%q", invalid.Code, sender.calls, invalid.Body.String())
	}
	valid := request(t, handler, validJSONFor(challenge.ID, challenge.Code), "application/json", "192.0.2.2:1234")
	if valid.Code != http.StatusAccepted || sender.calls != 1 {
		t.Fatalf("valid status=%d smtp=%d body=%q", valid.Code, sender.calls, valid.Body.String())
	}
}

func TestCorrectCaptchaNormalizesAnswerAndCallsSMTPOnce(t *testing.T) {
	manager := &captchaManagerStub{verification: contactcaptcha.VerificationValid}
	sender := &senderStub{}
	handler := NewHandler(sender).WithCaptcha(manager, nil, nil)
	challenge := captchaTestChallenge()
	answer := "  " + strings.ToLower(challenge.Code) + "\t"
	response := request(t, handler, validJSONFor(challenge.ID, answer), "application/json", "192.0.2.1:1234")
	if response.Code != http.StatusAccepted || manager.verifyCalls != 1 || manager.verifiedID != challenge.ID || manager.verifiedAnswer != challenge.Code || sender.calls != 1 {
		t.Fatalf("status=%d verify=%d id=%q answer=%q smtp=%d", response.Code, manager.verifyCalls, manager.verifiedID, manager.verifiedAnswer, sender.calls)
	}
}

func TestIncorrectCaptchaIsConsumedAndReplayIsGone(t *testing.T) {
	manager := mustContactCaptchaManager(t)
	challenge := mustContactChallenge(t, manager)
	sender := &senderStub{}
	handler := NewHandler(sender).WithCaptcha(manager, nil, nil)
	incorrectAnswer := differentCaptchaAnswer(challenge.Code)

	incorrect := request(t, handler, validJSONFor(challenge.ID, incorrectAnswer), "application/json", "192.0.2.1:1234")
	if incorrect.Code != http.StatusBadRequest || contactErrorCode(t, incorrect) != "captcha_incorrect" || sender.calls != 0 {
		t.Fatalf("incorrect status=%d smtp=%d body=%q", incorrect.Code, sender.calls, incorrect.Body.String())
	}
	replay := request(t, handler, validJSONFor(challenge.ID, challenge.Code), "application/json", "192.0.2.2:1234")
	if replay.Code != http.StatusGone || contactErrorCode(t, replay) != "captcha_expired" || sender.calls != 0 {
		t.Fatalf("replay status=%d smtp=%d body=%q", replay.Code, sender.calls, replay.Body.String())
	}
}

func TestSuccessfulCaptchaCannotBeReplayed(t *testing.T) {
	manager := mustContactCaptchaManager(t)
	challenge := mustContactChallenge(t, manager)
	sender := &senderStub{}
	handler := NewHandler(sender).WithCaptcha(manager, nil, nil)
	if response := request(t, handler, validJSONFor(challenge.ID, challenge.Code), "application/json", "192.0.2.1:1234"); response.Code != http.StatusAccepted {
		t.Fatal(response.Code, response.Body.String())
	}
	replay := request(t, handler, validJSONFor(challenge.ID, challenge.Code), "application/json", "192.0.2.2:1234")
	if replay.Code != http.StatusGone || contactErrorCode(t, replay) != "captcha_expired" || sender.calls != 1 {
		t.Fatalf("status=%d smtp=%d body=%q", replay.Code, sender.calls, replay.Body.String())
	}
}

func TestUnavailableCaptchaStatesShareGoneResponse(t *testing.T) {
	t.Run("expired", func(t *testing.T) {
		manager := &captchaManagerStub{verification: contactcaptcha.VerificationUnavailable}
		sender := &senderStub{}
		response := request(t, NewHandler(sender).WithCaptcha(manager, nil, nil), validJSON(), "application/json", "192.0.2.1:1234")
		if response.Code != http.StatusGone || contactErrorCode(t, response) != "captcha_expired" || sender.calls != 0 {
			t.Fatalf("status=%d smtp=%d body=%q", response.Code, sender.calls, response.Body.String())
		}
	})
	t.Run("unknown", func(t *testing.T) {
		manager := mustContactCaptchaManager(t)
		sender := &senderStub{}
		response := request(t, NewHandler(sender).WithCaptcha(manager, nil, nil), validJSON(), "application/json", "192.0.2.1:1234")
		if response.Code != http.StatusGone || contactErrorCode(t, response) != "captcha_expired" || sender.calls != 0 {
			t.Fatalf("status=%d smtp=%d body=%q", response.Code, sender.calls, response.Body.String())
		}
	})
}

func TestSMTPFailureLeavesValidCaptchaConsumed(t *testing.T) {
	manager := mustContactCaptchaManager(t)
	challenge := mustContactChallenge(t, manager)
	sender := &senderStub{err: ErrDelivery}
	handler := NewHandler(sender).WithCaptcha(manager, nil, nil)
	body := validJSONFor(challenge.ID, challenge.Code)

	failed := request(t, handler, body, "application/json", "192.0.2.1:1234")
	if failed.Code != http.StatusServiceUnavailable || contactErrorCode(t, failed) != "mail_delivery_failed" || sender.calls != 1 {
		t.Fatalf("failed status=%d smtp=%d body=%q", failed.Code, sender.calls, failed.Body.String())
	}
	replay := request(t, handler, body, "application/json", "192.0.2.2:1234")
	if replay.Code != http.StatusGone || contactErrorCode(t, replay) != "captcha_expired" || sender.calls != 1 {
		t.Fatalf("replay status=%d smtp=%d body=%q", replay.Code, sender.calls, replay.Body.String())
	}
}

func TestContactRateLimitAndJSONValidationPrecedeCaptchaVerification(t *testing.T) {
	manager := &captchaManagerStub{verification: contactcaptcha.VerificationValid}
	handler := NewHandler(&senderStub{}).WithCaptcha(manager, nil, nil)
	handler.limiter = ratelimit.NewMemory(1, time.Hour)
	invalidJSON := request(t, handler, `{`, "application/json", "192.0.2.1:1234")
	if invalidJSON.Code != http.StatusBadRequest || manager.verifyCalls != 0 {
		t.Fatalf("invalid JSON status=%d verify=%d", invalidJSON.Code, manager.verifyCalls)
	}
	limited := request(t, handler, validJSON(), "application/json", "192.0.2.1:9999")
	if limited.Code != http.StatusTooManyRequests || contactErrorCode(t, limited) != "rate_limit_exceeded" || manager.verifyCalls != 0 {
		t.Fatalf("limited status=%d verify=%d body=%q", limited.Code, manager.verifyCalls, limited.Body.String())
	}
}

func TestConcurrentContactPostsConsumeCaptchaOnceAndSendAtMostOnce(t *testing.T) {
	manager := mustContactCaptchaManager(t)
	challenge := mustContactChallenge(t, manager)
	sender := &atomicSender{}
	handler := NewHandler(sender).WithCaptcha(manager, nil, nil)
	body := validJSONFor(challenge.ID, challenge.Code)

	statuses := make(chan int, 2)
	var group sync.WaitGroup
	for index := range 2 {
		group.Add(1)
		go func() {
			defer group.Done()
			response := request(t, handler, body, "application/json", "192.0.2."+string(rune('1'+index))+":1234")
			statuses <- response.Code
		}()
	}
	group.Wait()
	close(statuses)
	counts := map[int]int{}
	for status := range statuses {
		counts[status]++
	}
	if counts[http.StatusAccepted] != 1 || counts[http.StatusGone] != 1 || sender.calls.Load() != 1 {
		t.Fatalf("statuses=%v smtp=%d", counts, sender.calls.Load())
	}
}

type atomicSender struct{ calls atomic.Int64 }

func (s *atomicSender) SendContactMessage(context.Context, Message) error {
	s.calls.Add(1)
	return nil
}

func mutateContactJSON(t *testing.T, mutate func(map[string]any)) string {
	t.Helper()
	var payload map[string]any
	if err := json.Unmarshal([]byte(validJSON()), &payload); err != nil {
		t.Fatal(err)
	}
	mutate(payload)
	content, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	return string(content)
}

func contactErrorCode(t *testing.T, response *httptest.ResponseRecorder) string {
	t.Helper()
	var payload struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode error response: %v body=%q", err, response.Body.String())
	}
	return payload.Error.Code
}

func mustContactCaptchaManager(t *testing.T) *contactcaptcha.Manager {
	t.Helper()
	manager, err := contactcaptcha.NewManager()
	if err != nil {
		t.Fatal(err)
	}
	return manager
}

func mustContactChallenge(t *testing.T, manager *contactcaptcha.Manager) contactcaptcha.Challenge {
	t.Helper()
	challenge, err := manager.Create()
	if err != nil {
		t.Fatal(err)
	}
	return challenge
}

func differentCaptchaAnswer(code string) string {
	replacement := byte('2')
	if code[0] == replacement {
		replacement = '3'
	}
	return string(replacement) + code[1:]
}
