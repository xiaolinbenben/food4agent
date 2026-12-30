package httpapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAdminUsersAndSettings(t *testing.T) {
	handler := testHandler(t)
	unauthorized := httptest.NewRecorder()
	handler.ServeHTTP(unauthorized, httptest.NewRequest(http.MethodGet, "/backend-api/admin/users", nil))
	if unauthorized.Code != http.StatusUnauthorized {
		t.Fatalf("users without session status = %d", unauthorized.Code)
	}

	login := httptest.NewRecorder()
	loginRequest := httptest.NewRequest(http.MethodPost, "/backend-api/admin/login", strings.NewReader(`{"username":"admin","password":"test-admin-password"}`))
	loginRequest.Header.Set("Content-Type", "application/json")
	handler.ServeHTTP(login, loginRequest)
	if login.Code != http.StatusOK {
		t.Fatalf("login status = %d", login.Code)
	}
	cookie := login.Result().Cookies()[0]

	register := httptest.NewRecorder()
	registerRequest := httptest.NewRequest(http.MethodPost, "/backend-api/accounts/register", strings.NewReader(`{"user_id":"admin-test","nickname":"测试用户","password":"password123"}`))
	registerRequest.Header.Set("Content-Type", "application/json")
	handler.ServeHTTP(register, registerRequest)
	if register.Code != http.StatusOK {
		t.Fatalf("register status = %d body = %s", register.Code, register.Body.String())
	}

	users := httptest.NewRecorder()
	usersRequest := httptest.NewRequest(http.MethodGet, "/backend-api/admin/users", nil)
	usersRequest.AddCookie(cookie)
	handler.ServeHTTP(users, usersRequest)
	if users.Code != http.StatusOK || !strings.Contains(users.Body.String(), `"user_id":"admin-test"`) {
		t.Fatalf("users status = %d body = %s", users.Code, users.Body.String())
	}

	settings := httptest.NewRecorder()
	settingsRequest := httptest.NewRequest(http.MethodGet, "/backend-api/admin/settings", nil)
	settingsRequest.AddCookie(cookie)
	handler.ServeHTTP(settings, settingsRequest)
	if settings.Code != http.StatusOK || !strings.Contains(settings.Body.String(), `"key":"SMTP_HOST"`) {
		t.Fatalf("settings status = %d body = %s", settings.Code, settings.Body.String())
	}

	save := httptest.NewRecorder()
	saveRequest := httptest.NewRequest(http.MethodPost, "/backend-api/admin/settings", strings.NewReader(`{"key":"agent.test","value":"value","description":"测试","is_secret":false}`))
	saveRequest.Header.Set("Content-Type", "application/json")
	saveRequest.AddCookie(cookie)
	handler.ServeHTTP(save, saveRequest)
	if save.Code != http.StatusOK || !strings.Contains(save.Body.String(), `"key":"agent.test"`) {
		t.Fatalf("save settings status = %d body = %s", save.Code, save.Body.String())
	}
}

func TestAdminSettingDeletionUsesPost(t *testing.T) {
	h := testHandler(t)
	login := callJSON(h, "POST", "/backend-api/admin/login", `{"username":"admin","password":"test-admin-password"}`, "")
	if login.Code != 200 {
		t.Fatal(login.Body)
	}
	cookie := login.Result().Cookies()[0].String()
	const settings = "/backend-api/admin/settings"
	save := callJSON(h, "POST", settings, `{"key":"test.removable","value":"test"}`, cookie)
	if save.Code != 200 {
		t.Fatal(save.Body)
	}
	if got := callJSON(h, "POST", settings+"/test.removable/delete", "", cookie); got.Code != 200 {
		t.Fatal(got.Body)
	}
	if got := getSkillFile(t, h, settings, cookie); got.Code != 200 || strings.Contains(got.Body.String(), "test.removable") {
		t.Fatal(got.Body)
	}
}
