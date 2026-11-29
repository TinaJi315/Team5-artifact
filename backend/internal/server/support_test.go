package server

import (
	"fmt"
	"testing"
)

func supportGet(c *client) int { return c.do("GET", "/api/support", nil, nil) }

// supportPost checks who may post; reading is open to everyone.
func agreeRules(cs ...*client) {
	for _, c := range cs {
		if code := c.do("POST", "/api/me/forum-rules", nil, nil); code != 200 {
			c.t.Fatalf("agree to rules = %d", code)
		}
	}
}

func supportPost(c *client) int {
	return c.do("POST", "/api/support", map[string]any{"category": "tech", "title": "Black screen", "body": "No picture"}, nil)
}

func TestSupportReadableByEveryone(t *testing.T) {
	s := newTestServer(t)
	anon := s.client(t)
	if code := supportGet(anon); code != 200 {
		t.Fatalf("logged out read = %d", code)
	}
	if code := supportPost(anon); code != 401 {
		t.Fatalf("logged out post = %d", code)
	}
	u := s.client(t)
	u.register("reader@x.test", "Reader")
	if code := supportGet(u); code != 200 {
		t.Fatalf("non-customer read = %d", code)
	}
}

func TestSupportAnySignedInUserCanPost(t *testing.T) {
	s := newTestServer(t)
	u := s.client(t)
	u.register("new@x.test", "New")
	if code := supportPost(u); code != 403 {
		t.Fatalf("post before agreeing to the rules = %d", code)
	}
	var me struct {
		Accepted bool `json:"forum_rules_accepted"`
	}
	u.do("GET", "/api/me", nil, &me)
	if me.Accepted {
		t.Fatal("new account shows rules accepted")
	}
	agreeRules(u)
	agreeRules(u) // agreeing twice is fine
	u.do("GET", "/api/me", nil, &me)
	if !me.Accepted {
		t.Fatal("rules not recorded")
	}
	if code := supportPost(u); code != 201 {
		t.Fatalf("post after agreeing = %d", code)
	}
}

func TestSupportLinkMustBeMine(t *testing.T) {
	w := newUsedWorld(t)
	cid := listedPC(t, w.s, w.staff, w.seller, w.cpu, w.gpu, 16, 1000, 80000)
	code, oid := placeUsedOrder(w.buyer, cid)
	if code != 201 {
		t.Fatalf("order = %d", code)
	}
	other := w.s.client(t)
	other.register("other@x.test", "Olive")
	sid := consignApply(t, other)
	mustMove(t, w.staff, sid, map[string]any{"to": "accepted_for_intake", "intake_instructions": "Drop off"})

	agreeRules(other, w.seller, w.buyer)
	post := map[string]any{"category": "order", "title": "Where is my order", "body": "Please help", "used_order_id": oid}
	if code := other.do("POST", "/api/support", post, nil); code != 404 {
		t.Fatalf("other's used order = %d", code)
	}
	if code := w.seller.do("POST", "/api/support", post, nil); code != 404 {
		t.Fatalf("seller linking buyer's order = %d", code)
	}
	var out struct {
		ID int64 `json:"id"`
	}
	if code := w.buyer.do("POST", "/api/support", post, &out); code != 201 {
		t.Fatalf("own = %d", code)
	}
	// a consignment link must be the poster's own too
	if code := w.buyer.do("POST", "/api/support", map[string]any{"category": "consignment", "title": "Not mine", "body": "x", "consignment_id": sid}, nil); code != 404 {
		t.Fatalf("other's consignment = %d", code)
	}

	path := fmt.Sprintf("/api/support/%d", out.ID)
	var user map[string]any
	if code := w.buyer.do("GET", path, nil, &user); code != 200 {
		t.Fatalf("get = %d", code)
	}
	for _, k := range []string{"link", "author_email"} {
		if _, ok := user[k]; ok {
			t.Errorf("non-staff sees %q", k)
		}
	}
	var list struct {
		Threads []map[string]any `json:"threads"`
	}
	other.do("GET", "/api/support", nil, &list)
	if len(list.Threads) != 1 {
		t.Fatalf("threads = %d", len(list.Threads))
	}
	for _, k := range []string{"link", "author_email"} {
		if _, ok := list.Threads[0][k]; ok {
			t.Errorf("non-staff list sees %q", k)
		}
	}
	var st map[string]any
	if code := w.staff.do("GET", path, nil, &st); code != 200 {
		t.Fatalf("staff get = %d", code)
	}
	if st["author_email"] != "buyer@x.test" {
		t.Errorf("author_email = %v", st["author_email"])
	}
	link, ok := st["link"].(map[string]any)
	if !ok || link["type"] != "used_order" || int64(link["id"].(float64)) != oid {
		t.Errorf("link = %v", st["link"])
	}
}

func TestSupportTwoLinks(t *testing.T) {
	s := newTestServer(t)
	staff := asRole(t, s, "staff@x.test", "staff")
	_, _, slug := shopFixture(t, staff, 2, 2)
	u := s.client(t)
	u.register("u@x.test", "Uma")
	oid := placeOrder(t, u, slug)
	cid := consignApply(t, u)
	agreeRules(u)
	code := u.do("POST", "/api/support", map[string]any{"category": "order", "title": "Two links", "body": "x",
		"shop_order_id": oid, "consignment_id": cid}, nil)
	if code != 400 {
		t.Fatalf("two links = %d", code)
	}
	if code := u.do("POST", "/api/support", map[string]any{"category": "bogus", "title": "Bad cat", "body": "x"}, nil); code != 400 {
		t.Fatalf("bad category = %d", code)
	}
}

func TestSolveNeedsReply(t *testing.T) {
	s := newTestServer(t)
	staff := asRole(t, s, "staff@x.test", "staff")
	_, _, slug := shopFixture(t, staff, 2, 2)
	u := s.client(t)
	u.register("u@x.test", "Uma")
	placeOrder(t, u, slug)
	agreeRules(u, staff)
	mk := func(title string) int64 {
		var out struct {
			ID int64 `json:"id"`
		}
		if code := u.do("POST", "/api/support", map[string]any{"category": "tech", "title": title, "body": "help"}, &out); code != 201 {
			t.Fatalf("create = %d", code)
		}
		return out.ID
	}
	a, b := mk("Thread A here"), mk("Thread B here")
	reply := func(c *client, id int64) {
		if code := c.do("POST", fmt.Sprintf("/api/support/%d/replies", id), map[string]any{"body": "try this"}, nil); code != 201 {
			t.Fatalf("reply = %d", code)
		}
	}
	reply(staff, a)
	reply(staff, b)
	var ta, tb struct {
		ReplyList []struct {
			ID      int64 `json:"id"`
			IsStaff bool  `json:"is_staff"`
		} `json:"reply_list"`
	}
	u.do("GET", fmt.Sprintf("/api/support/%d", a), nil, &ta)
	u.do("GET", fmt.Sprintf("/api/support/%d", b), nil, &tb)
	if len(ta.ReplyList) != 1 || !ta.ReplyList[0].IsStaff {
		t.Fatalf("replies = %+v", ta.ReplyList)
	}
	statusPath := fmt.Sprintf("/api/support/%d/status", a)
	if code := u.do("POST", statusPath, map[string]any{"status": "contacted"}, nil); code != 403 {
		t.Errorf("customer status = %d", code)
	}
	if code := staff.do("POST", statusPath, map[string]any{"status": "solved"}, nil); code != 400 {
		t.Errorf("no reply id = %d", code)
	}
	if code := staff.do("POST", statusPath, map[string]any{"status": "solved", "solved_reply_id": tb.ReplyList[0].ID}, nil); code != 400 {
		t.Errorf("other thread's reply = %d", code)
	}
	if code := staff.do("POST", statusPath, map[string]any{"status": "solved", "solved_reply_id": ta.ReplyList[0].ID}, nil); code != 200 {
		t.Fatalf("valid = %d", code)
	}
	var got struct {
		Status        string `json:"status"`
		SolvedReplyID *int64 `json:"solved_reply_id"`
	}
	u.do("GET", fmt.Sprintf("/api/support/%d", a), nil, &got)
	if got.Status != "solved" || got.SolvedReplyID == nil || *got.SolvedReplyID != ta.ReplyList[0].ID {
		t.Errorf("thread = %+v", got)
	}
	if code := staff.do("POST", statusPath, map[string]any{"status": "open"}, nil); code != 200 {
		t.Errorf("reopen = %d", code)
	}
}
