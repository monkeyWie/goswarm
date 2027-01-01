package host

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/monkeyWie/goswarm/internal/config"
	"github.com/monkeyWie/goswarm/internal/control"
	"github.com/monkeyWie/goswarm/internal/tokens"
)

func TestTokenUsageAccess(t *testing.T) {
	ctx := t.Context()
	c, err := config.Load(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	d := &control.Dispatcher{Execute: func(control.Request, func() control.Response) control.Response {
		t.Fatal("read created a receipt")
		return control.Response{}
	}}
	m := New(c, d, nil)
	d.Local = m.Local
	m.state.Identity.ID = "host"
	g := Grant{Key: "key", Pairing: "pairing"}
	m.state.Grants = map[string]Grant{"phone": g}
	q := tokens.Calendar(time.Now())
	raw, _ := json.Marshal(q)
	req := control.Request{Method: tokens.Method, Params: raw}
	reads := 0
	var revoke bool
	d.ReadTokens = func(_ context.Context, in tokens.Query) (tokens.Page, error) {
		reads++
		if in.First != q.First || len(in.Starts) != tokens.Days+1 {
			t.Fatal("bad calendar")
		}
		if revoke {
			m.cfg.PairedTokenUsage = false
		}
		return tokens.Page{Epoch: "source", After: 17}, nil
	}
	check := func(resp control.Response, denied bool) {
		t.Helper()
		var page tokens.Page
		if resp.Error != "" || json.Unmarshal(resp.Result, &page) != nil || page.Denied != denied || denied && page.Epoch != "" || !denied && page.After != 17 {
			t.Fatalf("unexpected response %s %s", resp.Error, resp.Result)
		}
	}
	peer := control.WithRemoteIdentity(ctx, "host/phone")
	check(d.HandleRequest(ctx, req), false)
	check(d.HandleRemote(ctx, req), true)
	check(d.HandleRemote(peer, req), true)
	if reads != 1 {
		t.Fatal("unauthorized query reached the index")
	}
	enable := control.Request{Method: "host.tokens.enabled", Params: []byte(`{"enabled":true}`)}
	if d.HandleRemote(peer, enable).Error == "" {
		t.Fatal("remote peer enabled its own access")
	}
	if r := d.HandleRequest(ctx, enable); r.Error != "" {
		t.Fatal(r.Error)
	}
	saved, err := config.Load(c.DataDir)
	if err != nil || !saved.PairedTokenUsage {
		t.Fatal("missing saved permission", err)
	}
	check(d.HandleRemote(peer, req), false)
	check(d.HandleRemote(control.WithRemoteIdentity(ctx, "other/phone"), req), true)
	for _, bad := range []Grant{{Key: "key"}, {Key: "key", Pairing: "x", Revoked: true}, {Key: "key", Pairing: "x", Expires: time.Now().Unix() - 1}} {
		m.state.Grants["phone"] = bad
		check(d.HandleRemote(peer, req), true)
	}
	m.state.Grants["phone"] = g
	revoke = true
	check(d.HandleRemote(peer, req), true)
	revoke = false
	m.accountKeys = map[string]accountPeer{"phone": {Binding: "binding", key: "key"}}
	check(d.HandleRemote(peer, req), false)
	delete(m.accountKeys, "phone")
	check(d.HandleRemote(peer, req), true)
}
