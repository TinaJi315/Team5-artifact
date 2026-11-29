package server

import "testing"

func TestRegisterLoginMe(t *testing.T) {
	s := newTestServer(t)
	c := s.client(t)
	if code := c.do("POST", "/api/auth/register", map[string]string{"email": "a@x.test", "password": testPassword, "display_name": "Alice"}, nil); code != 201 {
		t.Fatalf("register status %d", code)
	}
	var me struct {
		User struct {
			Email string `json:"email"`
			Role  string `json:"role"`
		} `json:"user"`
		StoreName string `json:"store_name"`
	}
	if code := c.do("GET", "/api/me", nil, &me); code != 200 {
		t.Fatalf("me status %d", code)
	}
	if me.User.Email != "a@x.test" || me.User.Role != "user" || me.StoreName != "Team5" {
		t.Fatalf("unexpected me: %+v", me)
	}
	// a fresh client can log in with the password
	c2 := s.client(t)
	if code := c2.do("POST", "/api/auth/login", map[string]string{"email": "A@x.test", "password": testPassword}, nil); code != 200 {
		t.Fatalf("login status %d", code)
	}
	if code := c2.do("POST", "/api/auth/login", map[string]string{"email": "a@x.test", "password": "wrong password!"}, nil); code != 401 {
		t.Fatalf("bad login status %d", code)
	}
}

func TestRoles(t *testing.T) {
	s := newTestServer(t)
	user := s.client(t)
	user.register("u@x.test", "Una")
	if code := user.do("GET", "/api/admin/users", nil, nil); code != 403 {
		t.Fatalf("user admin/users = %d, want 403", code)
	}
	if code := s.client(t).do("GET", "/api/admin/users", nil, nil); code != 401 {
		t.Fatalf("anon admin/users = %d, want 401", code)
	}
	staff := asRole(t, s, "staff@x.test", "staff")
	if code := staff.do("GET", "/api/admin/hw-models", nil, nil); code != 200 {
		t.Fatalf("staff hw-models = %d", code)
	}
	if code := staff.do("GET", "/api/admin/users", nil, nil); code != 403 {
		t.Fatalf("staff users = %d, want 403", code)
	}
	admin := asRole(t, s, "admin@x.test", "admin")
	var list struct {
		Users []struct {
			ID   int64  `json:"id"`
			Role string `json:"role"`
		} `json:"users"`
	}
	if code := admin.do("GET", "/api/admin/users", nil, &list); code != 200 || len(list.Users) != 3 {
		t.Fatalf("admin users = %d, %d users", code, len(list.Users))
	}
	if code := admin.do("POST", "/api/admin/users/1/role", map[string]string{"role": "boss"}, nil); code != 400 {
		t.Fatalf("role boss = %d, want 400", code)
	}
	if code := admin.do("POST", "/api/admin/users/1/role", map[string]string{"role": "staff"}, nil); code != 200 {
		t.Fatalf("role staff = %d", code)
	}
}

func TestSettings(t *testing.T) {
	s := newTestServer(t)
	admin := asRole(t, s, "admin@x.test", "admin")
	set := func(c *client, k, v string) int {
		return c.do("POST", "/api/admin/settings", map[string]string{"key": k, "value": v}, nil)
	}
	if code := set(admin, "fee_percent", "60"); code != 400 {
		t.Fatalf("fee 60 = %d, want 400", code)
	}
	if code := set(admin, "fee_percent", "12"); code != 200 {
		t.Fatalf("fee 12 = %d", code)
	}
	var pub struct {
		StoreName string `json:"store_name"`
		Fee       int    `json:"fee_percent"`
		Days      int    `json:"used_guarantee_days"`
	}
	if code := s.client(t).do("GET", "/api/settings/public", nil, &pub); code != 200 || pub.Fee != 12 || pub.Days != 30 || pub.StoreName != "Team5" {
		t.Fatalf("public settings = %d %+v", code, pub)
	}
	if code := set(admin, "used_guarantee_days", "0"); code != 400 {
		t.Fatalf("days 0 = %d, want 400", code)
	}
	if code := set(admin, "nope", "1"); code != 400 {
		t.Fatalf("unknown key = %d, want 400", code)
	}
	staff := asRole(t, s, "staff@x.test", "staff")
	if code := set(staff, "fee_percent", "10"); code != 403 {
		t.Fatalf("staff set = %d, want 403", code)
	}
}
