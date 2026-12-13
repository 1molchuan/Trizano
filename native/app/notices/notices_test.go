package notices

// The behaviors of the notices, each one a test below; the web's own
// (PairingRequests.tsx, NodeUpdate.tsx, EntryFallbackBanner.tsx) are the
// reference.
//
// Pairing cards
//  1. The sample pairing shows as a card: 设备, 「Safari · iPad」请求登录,
//     where it came from and to compare the code, the code, 拒绝 and 批准.
//     (TestPairingCardTells)
//  2. 批准 sends the approval of that pairing, and the card goes with the
//     pairing. (TestApprovePairing)
//  3. 拒绝 sends the refusal. (TestRejectPairing)
//  4. A pairing the device has not proven yet waits: 等待对方验证… sends
//     nothing, 拒绝 still works, and the answer of the proof turns it into
//     批准 in the same card. (TestUnprovenPairingWaits)
//  5. While a decision is on its way the buttons are off and a second press
//     sends nothing. (TestDecisionsGoOneAtATime)
//  6. A failed decision toasts 无法批准 with the error as it is, and the card
//     stays, its buttons on again. (TestFailedDecisionToasts)
//  7. A pairing decided elsewhere takes its card with it at once, and
//     nothing is left when no request is. (TestDecidedElsewhereGoes)
//  8. A card's request ends with the card: the pairing taken away while its
//     decision is on its way. (TestDecisionEndsWithTheCard)
// Node and entry enrollments
//  9. A node enrollment shows 节点, 「build-box」请求接入, who and where
//     from, the key, the field for the node's code and what approving
//     lets it do. (TestNodeEnrollmentCardTells)
// 10. An entry enrollment says so: 入口, 请求作为入口加入, the new entry's
//     code and what it can sign. (TestEntryEnrollmentCardTells)
// 11. Waiting for the proof: the field is off and the button says
//     等待节点验证… (等待对方验证… for an entry). (TestUnprovenEnrollmentWaits)
// 12. The field takes digits only, six at most. (TestCodeTakesSixDigits)
// 13. 允许接入 sends nothing short of six digits, and sends the code at six.
//     (TestApproveNeedsTheCode)
// 14. Enter in the field approves once the code is complete, and does
//     nothing before. (TestEnterApproves)
// 15. 拒绝 refuses without the code. (TestRejectEnrollment)
// 16. A wrong code toasts 无法批准节点 with the hub's words, and the card keeps
//     the digits; a failed refusal of an entry toasts 无法拒绝入口.
//     (TestFailedEnrollmentDecisionsToast)
// 17. The card of an enrollment something shows inline goes while it does
//     (Suppress) and comes back (Unsuppress); the others stay.
//     (TestSuppressedEnrollmentHasNoCard)
// 18. What was typed in a card stays while the list around it changes.
//     (TestTypedCodeStaysWhenTheListChanges)
// Layout
// 19. The stack is 336 wide at the window's top right, 16 from the edges, and
//     as wide as the window less 32 in a narrower one. (TestStackFollowsTheWindow)
// 20. A change to one card makes no node of the others. (TestOneCardChangeMakesNothingElse)
// "待更新"
// 21. PendingUpdate says what an online node on another build waits for: the
//     build, and the update once its turns end; for an ssh node, and for a
//     reverse one. (TestPendingUpdateOfOnlineNodes)
// 22. It says nothing for a node on the entry's build or not online.
//     (TestNoPendingUpdate)
// 23. The mark shows while the node waits and goes as it stops, and hovering
//     it tells the note in full. (TestPendingBadgeFollowsTheNode)
// Fallback banner
// 24. Down for less than ten seconds shows nothing; at ten it offers the
//     other entries, "title（host）↗" each, at most three, never this one;
//     a link opens its origin. (TestBannerOffersOtherEntries)
// 25. 关闭提示 hides it for as long as the stream stays down, and the next
//     outage shows it again after ten seconds. (TestBannerClosesUntilTheNextOutage)
// 26. The stream back before ten seconds shows nothing, and leaves no timer.
//     (TestBannerWaitsTenSeconds)
// 27. With no other entry, or while only connecting, it never shows.
//     (TestBannerNeedsOtherEntries)

import (
	"context"
	"os"
	"slices"
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	"github.com/egoist/mygo/ui"

	hubv1 "github.com/1molchuan/trizano/server/gen/trizano/hub/v1"
	"github.com/1molchuan/trizano/server/gen/trizano/hub/v1/hubv1connect"

	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/fixture"
	"github.com/1molchuan/trizano/native/state"
)

// TestMain keeps the store the views write in a directory of the tests'.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "notices-test")
	if err != nil {
		panic(err)
	}
	os.Setenv("XDG_CONFIG_HOME", dir)
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

// recorder is the fixture's actions with the decisions noted, and, while
// hold is set, calls that wait for the test to finish them.
type recorder struct {
	state.Actions
	hold    bool
	pairs   []*hubv1.DecidePairingRequest
	enrolls []*hubv1.DecideNodeEnrollmentRequest
	waiting []waiting
}

type waiting struct {
	fn   func(context.Context) error
	done func(error)
	do   func(func(context.Context) error, func(error)) func()
	gone *bool
}

func (r *recorder) Hub() *state.HubClients {
	h := *r.Actions.Hub()
	h.Devices = devices{h.Devices, r}
	h.Nodes = nodes{h.Nodes, r}
	return &h
}

// Scope is the component's: the calls made in it end with the component, as
// a real scope's do, which the fixture's does not keep.
func (r *recorder) Scope() state.Scope {
	h := held{Scope: r.Actions.Scope(), r: r, gone: new(bool)}
	ui.OnCleanup(func() { *h.gone = true })
	return h
}

// finish ends the first call that waits: with err, as the hub's answer, or
// by making it as the fixture does. A call of a component that went does not
// come back.
func (r *recorder) finish(err error) {
	w := r.waiting[0]
	r.waiting = r.waiting[1:]
	switch {
	case *w.gone:
	case err != nil:
		w.done(err)
	default:
		w.do(w.fn, w.done)
	}
}

type held struct {
	state.Scope
	r    *recorder
	gone *bool
}

func (h held) Do(fn func(context.Context) error, done func(error)) func() {
	if !h.r.hold {
		return h.Scope.Do(fn, done)
	}
	h.r.waiting = append(h.r.waiting, waiting{fn, done, h.Scope.Do, h.gone})
	return func() {}
}

type devices struct {
	hubv1connect.DeviceServiceClient
	r *recorder
}

func (d devices) DecidePairing(ctx context.Context, req *hubv1.DecidePairingRequest) (*hubv1.DecidePairingResponse, error) {
	d.r.pairs = append(d.r.pairs, req)
	return d.DeviceServiceClient.DecidePairing(ctx, req)
}

type nodes struct {
	hubv1connect.NodeServiceClient
	r *recorder
}

func (n nodes) DecideNodeEnrollment(ctx context.Context, req *hubv1.DecideNodeEnrollmentRequest) (*hubv1.DecideNodeEnrollmentResponse, error) {
	n.r.enrolls = append(n.r.enrolls, req)
	return n.NodeServiceClient.DecideNodeEnrollment(ctx, req)
}

// rig is a window of the requests' stack over the fixture's hub.
type rig struct {
	t   *testing.T
	tt  *ui.Tester
	m   *state.App
	act *recorder
}

func newRig(t *testing.T, w, h float32) *rig {
	r := &rig{t: t}
	r.tt = ui.NewTester(func() {
		theme.Use()
		r.m = state.New()
		r.act = &recorder{Actions: fixture.NewInstant(r.m)}
		Requests(r.m, r.act)
	}, w, h)
	r.tt.SetLocale(theme.Locale)
	t.Cleanup(r.tt.Close)
	r.tt.Frame()
	fixture.Requests(r.m, time.Now())
	r.tt.Frame()
	return r
}

// put replaces what waits at the hub.
func (r *rig) put(p []*hubv1.Pairing, e []*hubv1.NodeEnrollment) {
	r.m.Pairings.Set(p)
	r.m.NodeEnrollments.Set(e)
	r.tt.Frame()
}

func (r *rig) click(label string) {
	r.t.Helper()
	if err := r.tt.Click(label); err != nil {
		r.t.Fatal(err)
	}
}

func (r *rig) has(texts ...string) bool {
	r.t.Helper()
	ok := true
	for _, s := range texts {
		if !r.tt.HasText(s) {
			r.t.Errorf("no %q in %q", s, r.tt.Texts())
			ok = false
		}
	}
	return ok
}

func (r *rig) hasNot(texts ...string) {
	r.t.Helper()
	for _, s := range texts {
		if r.tt.HasText(s) {
			r.t.Errorf("%q in %q", s, r.tt.Texts())
		}
	}
}

func pairing(id, title string, proven bool) *hubv1.Pairing {
	return &hubv1.Pairing{Pairing: id, Title: title, Code: "123456", RemoteAddr: "192.0.2.1:1", Proven: proven}
}

func enrollment(id string, role hubv1.EnrollmentRole, proven bool) *hubv1.NodeEnrollment {
	return &hubv1.NodeEnrollment{Enrollment: id, Title: "box-" + id, Code: fixture.EnrollmentCode, RemoteAddr: "192.0.2.2:2", Proven: proven, Role: role}
}

const (
	asNode  = hubv1.EnrollmentRole_ENROLLMENT_ROLE_NODE
	asEntry = hubv1.EnrollmentRole_ENROLLMENT_ROLE_ENTRY
)

func TestPairingCardTells(t *testing.T) {
	r := newRig(t, 1200, 800)
	r.has("设备", "「Safari · iPad」请求登录", "来自 192.0.2.14:49822，确认对方屏幕上的验证码一致", "482913", "拒绝", "批准", "Safari · iPad 请求登录")
}

func TestApprovePairing(t *testing.T) {
	r := newRig(t, 1200, 800)
	r.click("批准")
	if len(r.act.pairs) != 1 || r.act.pairs[0].GetPairing() != "p1" || !r.act.pairs[0].GetApprove() {
		t.Fatalf("requests %v", r.act.pairs)
	}
	r.tt.Frame()
	r.hasNot("「Safari · iPad」请求登录")
}

func TestRejectPairing(t *testing.T) {
	r := newRig(t, 1200, 800)
	r.put([]*hubv1.Pairing{pairing("a", "Pixel", true)}, nil)
	r.click("拒绝")
	if len(r.act.pairs) != 1 || r.act.pairs[0].GetApprove() {
		t.Fatalf("requests %v", r.act.pairs)
	}
	r.hasNot("「Pixel」请求登录")
}

func TestUnprovenPairingWaits(t *testing.T) {
	r := newRig(t, 1200, 800)
	r.put([]*hubv1.Pairing{pairing("a", "Pixel", false)}, nil)
	r.has("等待对方验证…")
	r.hasNot("批准")
	r.click("等待对方验证…")
	if len(r.act.pairs) != 0 {
		t.Fatalf("requests %v", r.act.pairs)
	}
	r.put([]*hubv1.Pairing{pairing("a", "Pixel", true)}, nil)
	r.has("批准", "「Pixel」请求登录")
	r.hasNot("等待对方验证…")
}

func TestDecisionsGoOneAtATime(t *testing.T) {
	r := newRig(t, 1200, 800)
	r.act.hold = true
	r.click("批准")
	r.click("批准")
	r.click("拒绝")
	if len(r.act.waiting) != 1 {
		t.Fatalf("%d calls wait, want 1", len(r.act.waiting))
	}
	r.act.finish(nil)
	if len(r.act.pairs) != 1 {
		t.Fatalf("requests %v", r.act.pairs)
	}
}

func TestFailedDecisionToasts(t *testing.T) {
	r := newRig(t, 1200, 800)
	r.act.hold = true
	r.click("批准")
	r.act.finish(connect.NewError(connect.CodeInternal, "hub 出错了"))
	r.tt.Frame()
	r.has("无法批准", "hub 出错了", "「Safari · iPad」请求登录")
	r.act.hold = false
	r.click("批准")
	if len(r.act.pairs) != 1 {
		t.Fatalf("the card's buttons stayed off: requests %v", r.act.pairs)
	}
}

func TestDecidedElsewhereGoes(t *testing.T) {
	r := newRig(t, 1200, 800)
	r.put([]*hubv1.Pairing{pairing("a", "Pixel", true), pairing("b", "iPhone", true)}, nil)
	r.has("「Pixel」请求登录", "「iPhone」请求登录")
	r.put([]*hubv1.Pairing{pairing("b", "iPhone", true)}, nil)
	r.hasNot("「Pixel」请求登录")
	r.has("「iPhone」请求登录")
	r.put(nil, nil)
	if _, shows := r.tt.Find("拒绝"); shows {
		t.Errorf("a card is left: %q", r.tt.Texts())
	}
}

func TestDecisionEndsWithTheCard(t *testing.T) {
	r := newRig(t, 1200, 800)
	r.act.hold = true
	r.click("批准")
	r.put(nil, nil)
	// The call ends with the card: its failure goes nowhere.
	r.act.finish(connect.NewError(connect.CodeCanceled, "canceled"))
	r.tt.Frame()
	r.hasNot("无法批准")
}

func TestNodeEnrollmentCardTells(t *testing.T) {
	r := newRig(t, 1200, 800)
	r.has("节点", "「build-box」请求接入", "ci@build-box · linux/amd64", "来自 203.0.113.7:51234 · SHA256:3f1c9a",
		"批准后，该节点可经跨节点委派编排其他节点。", "允许接入", "build-box 请求注册为节点")
}

func TestEntryEnrollmentCardTells(t *testing.T) {
	r := newRig(t, 1200, 800)
	r.put(nil, []*hubv1.NodeEnrollment{enrollment("x", asEntry, true)})
	r.has("入口", "「box-x」请求作为入口加入", "来自 192.0.2.2:2",
		"批准后，这台入口也能签名册（批准或移除设备、节点和入口），请确认是你自己的机器。", "box-x 请求作为入口加入")
	r.hasNot("ci@", "SHA256")
}

func TestUnprovenEnrollmentWaits(t *testing.T) {
	r := newRig(t, 1200, 800)
	r.put(nil, []*hubv1.NodeEnrollment{enrollment("a", asNode, false)})
	r.has("等待节点验证…")
	r.tt.Focus("节点 6 位验证码")
	r.tt.Type("246810")
	r.click("等待节点验证…")
	if len(r.act.enrolls) != 0 {
		t.Fatalf("requests %v", r.act.enrolls)
	}
	r.put(nil, []*hubv1.NodeEnrollment{enrollment("a", asEntry, false)})
	r.has("等待对方验证…")
}

// type fills the code field of the enrollment card.
func (r *rig) typeCode(label, text string) {
	r.t.Helper()
	if err := r.tt.Focus(label); err != nil {
		r.t.Fatal(err)
	}
	r.tt.Type(text)
}

func TestCodeTakesSixDigits(t *testing.T) {
	r := newRig(t, 1200, 800)
	r.typeCode("节点 6 位验证码", "24a6-81 0975")
	r.click("允许接入")
	if len(r.act.enrolls) != 1 || r.act.enrolls[0].GetCode() != "246810" {
		t.Fatalf("requests %v", r.act.enrolls)
	}
}

func TestApproveNeedsTheCode(t *testing.T) {
	r := newRig(t, 1200, 800)
	r.typeCode("节点 6 位验证码", "24681")
	r.click("允许接入")
	if len(r.act.enrolls) != 0 {
		t.Fatalf("approved with five digits: %v", r.act.enrolls)
	}
	r.typeCode("节点 6 位验证码", "0")
	r.click("允许接入")
	if len(r.act.enrolls) != 1 || r.act.enrolls[0].GetEnrollment() != "e1" || !r.act.enrolls[0].GetApprove() || r.act.enrolls[0].GetCode() != "246810" {
		t.Fatalf("requests %v", r.act.enrolls)
	}
	r.tt.Frame()
	r.hasNot("「build-box」请求接入")
}

func TestEnterApproves(t *testing.T) {
	r := newRig(t, 1200, 800)
	r.typeCode("节点 6 位验证码", "2468")
	r.tt.Key(0, ui.KeyEnter)
	if len(r.act.enrolls) != 0 {
		t.Fatalf("Enter approved with four digits: %v", r.act.enrolls)
	}
	r.tt.Type("10")
	r.tt.Key(0, ui.KeyEnter)
	if len(r.act.enrolls) != 1 || !r.act.enrolls[0].GetApprove() {
		t.Fatalf("requests %v", r.act.enrolls)
	}
}

func TestRejectEnrollment(t *testing.T) {
	r := newRig(t, 1200, 800)
	r.put(nil, r.m.NodeEnrollments.Peek())
	r.typeCode("节点 6 位验证码", "246810")
	r.click("拒绝")
	if len(r.act.enrolls) != 1 || r.act.enrolls[0].GetApprove() || r.act.enrolls[0].GetCode() != "" {
		t.Fatalf("requests %v", r.act.enrolls)
	}
}

func TestFailedEnrollmentDecisionsToast(t *testing.T) {
	r := newRig(t, 1200, 800)
	r.typeCode("节点 6 位验证码", "000000")
	r.click("允许接入")
	r.tt.Frame()
	r.has("无法批准节点", "验证码不正确", "「build-box」请求接入")
	r.put(nil, []*hubv1.NodeEnrollment{enrollment("x", asEntry, true)})
	r.act.hold = true
	r.click("拒绝")
	r.act.finish(connect.NewError(connect.CodeInternal, "没有成功"))
	r.tt.Frame()
	r.has("无法拒绝入口", "没有成功")
}

func TestSuppressedEnrollmentHasNoCard(t *testing.T) {
	r := newRig(t, 1200, 800)
	r.put(nil, []*hubv1.NodeEnrollment{enrollment("a", asNode, true), enrollment("b", asNode, true)})
	Suppress(r.m, "a")
	r.tt.Frame()
	r.hasNot("「box-a」请求接入")
	r.has("「box-b」请求接入")
	Unsuppress(r.m, "a")
	r.tt.Frame()
	r.has("「box-a」请求接入", "「box-b」请求接入")
}

func TestTypedCodeStaysWhenTheListChanges(t *testing.T) {
	r := newRig(t, 1200, 800)
	r.put(nil, []*hubv1.NodeEnrollment{enrollment("a", asNode, true)})
	r.typeCode("节点 6 位验证码", "2468")
	r.put(nil, []*hubv1.NodeEnrollment{enrollment("a", asNode, true), enrollment("b", asNode, false)})
	r.tt.Type("10")
	r.click("允许接入")
	if len(r.act.enrolls) != 1 || r.act.enrolls[0].GetCode() != "246810" {
		t.Fatalf("requests %v", r.act.enrolls)
	}
}

func TestStackFollowsTheWindow(t *testing.T) {
	r := newRig(t, 1200, 800)
	r.put([]*hubv1.Pairing{pairing("a", "Pixel", true)}, nil)
	box, ok := r.tt.Find("Pixel 请求登录")
	if !ok || box.W != 336 || box.X+box.W != 1200-16 || box.Y != 16 {
		t.Errorf("wide: %+v", box)
	}
	r.tt.Resize(320, 800)
	r.tt.Frame()
	box, _ = r.tt.Find("Pixel 请求登录")
	if box.W != 320-32 || box.X != 16 {
		t.Errorf("narrow: %+v", box)
	}
}

func TestOneCardChangeMakesNothingElse(t *testing.T) {
	r := newRig(t, 1200, 800)
	list := []*hubv1.Pairing{pairing("a", "Pixel", true), pairing("b", "iPhone", false), pairing("c", "Galaxy", true)}
	r.put(list, nil)
	before := r.tt.Stats()
	list = slices.Clone(list)
	list[1] = pairing("b", "iPhone", true)
	r.put(list, nil)
	if made := r.tt.Stats().Made - before.Made; made != 0 {
		t.Errorf("a change to one card made %d nodes", made)
	}
	r.hasNot("等待对方验证…")
}

// node is a node of the hub's in the state.
func node(st hubv1.NodeState, kind hubv1.NodeKind, build string) *hubv1.Node {
	return &hubv1.Node{State: st, Kind: kind, PendingBuild: build}
}

const (
	online = hubv1.NodeState_NODE_STATE_ONLINE
	ssh    = hubv1.NodeKind_NODE_KIND_SSH
	back   = hubv1.NodeKind_NODE_KIND_REVERSE
)

func TestPendingUpdateOfOnlineNodes(t *testing.T) {
	const want = "节点有新版本（13a8e8e1ab69），当前对话结束后自动更新"
	for _, kind := range []hubv1.NodeKind{ssh, back} {
		if got := PendingUpdate(node(online, kind, "13a8e8e1ab69")); got != want {
			t.Errorf("%v: %q", kind, got)
		}
	}
}

func TestNoPendingUpdate(t *testing.T) {
	if got := PendingUpdate(node(online, ssh, "")); got != "" {
		t.Errorf("on the entry's build: %q", got)
	}
	if got := PendingUpdate(node(hubv1.NodeState_NODE_STATE_CONNECTING, ssh, "13a8e8e1ab69")); got != "" {
		t.Errorf("connecting: %q", got)
	}
}

func TestPendingBadgeFollowsTheNode(t *testing.T) {
	var n *state.Node
	tt := ui.NewTester(func() {
		theme.Use()
		n = state.NewNode("n", node(online, ssh, ""))
		PendingUpdateBadge(n)
	}, 300, 100)
	tt.SetLocale(theme.Locale)
	t.Cleanup(tt.Close)
	tt.Frame()
	if tt.HasText("待更新") {
		t.Fatalf("shows with no build waiting: %q", tt.Texts())
	}
	n.Info.Set(node(online, ssh, "13a8e8e1ab69"))
	tt.Frame()
	if !tt.HasText("待更新") {
		t.Fatalf("texts %q", tt.Texts())
	}
	if err := tt.Hover("待更新"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if !tt.HasText("节点有新版本（13a8e8e1ab69），当前对话结束后自动更新") {
		t.Errorf("no note on hover: %q", tt.Texts())
	}
	n.Info.Set(node(online, ssh, ""))
	tt.Frame()
	if tt.HasText("待更新") {
		t.Errorf("stays after the node caught up: %q", tt.Texts())
	}
}

const here = "https://hub-a.example.net"

func entries(origins ...string) []*hubv1.Entry {
	var out []*hubv1.Entry
	for i, o := range origins {
		out = append(out, &hubv1.Entry{Name: "entries/" + string(rune('a'+i)), Title: "入口" + string(rune('A'+i)), Origin: o})
	}
	return out
}

// bannerRig is a window of the banner at the entry `here`.
func bannerRig(t *testing.T, list []*hubv1.Entry) (*ui.Tester, *state.App) {
	var m *state.App
	tt := ui.NewTester(func() {
		theme.Use()
		m = state.New()
		Banner(m, here)
	}, 800, 200)
	tt.SetLocale(theme.Locale)
	t.Cleanup(tt.Close)
	m.Entries.Set(list)
	tt.Frame()
	return tt, m
}

const bannerText = "当前入口暂时连不上，可以改用其他入口："

func TestBannerOffersOtherEntries(t *testing.T) {
	tt, m := bannerRig(t, entries(here, "https://hub-b.example.net", "https://hub-c.example.net:8443", "https://hub-d.example.net", "https://hub-e.example.net"))
	m.Stream.Set(state.Reconnecting)
	tt.Advance(9 * time.Second)
	if tt.HasText(bannerText) {
		t.Fatalf("shows after nine seconds: %q", tt.Texts())
	}
	tt.Advance(2 * time.Second)
	for _, want := range []string{bannerText, "入口B（hub-b.example.net）↗", "入口C（hub-c.example.net:8443）↗", "入口D（hub-d.example.net）↗"} {
		if !tt.HasText(want) {
			t.Errorf("no %q in %q", want, tt.Texts())
		}
	}
	for _, not := range []string{"入口A", "入口E"} {
		if tt.HasText(not) {
			t.Errorf("%q in %q", not, tt.Texts())
		}
	}
	if err := tt.Click("入口C（hub-c.example.net:8443）↗"); err != nil {
		t.Fatal(err)
	}
	if got := tt.OpenedURLs(); !slices.Equal(got, []string{"https://hub-c.example.net:8443"}) {
		t.Errorf("opened %q", got)
	}
}

func TestBannerClosesUntilTheNextOutage(t *testing.T) {
	tt, m := bannerRig(t, entries(here, "https://hub-b.example.net"))
	m.Stream.Set(state.Reconnecting)
	tt.Advance(11 * time.Second)
	if err := tt.Click("关闭提示"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(30 * time.Second)
	if tt.HasText(bannerText) {
		t.Fatalf("back while the stream is still down: %q", tt.Texts())
	}
	m.Stream.Set(state.Live)
	tt.Frame()
	m.Stream.Set(state.Reconnecting)
	tt.Advance(9 * time.Second)
	if tt.HasText(bannerText) {
		t.Fatalf("shows before ten seconds of the next outage: %q", tt.Texts())
	}
	tt.Advance(2 * time.Second)
	if !tt.HasText(bannerText) {
		t.Errorf("no banner in the next outage: %q", tt.Texts())
	}
}

func TestBannerWaitsTenSeconds(t *testing.T) {
	tt, m := bannerRig(t, entries(here, "https://hub-b.example.net"))
	m.Stream.Set(state.Reconnecting)
	tt.Advance(5 * time.Second)
	m.Stream.Set(state.Live)
	tt.Advance(time.Second)
	if n := tt.Timers(); n != 0 {
		t.Errorf("%d timers stay", n)
	}
	tt.Advance(30 * time.Second)
	if tt.HasText(bannerText) {
		t.Errorf("shows after the stream came back: %q", tt.Texts())
	}
}

func TestBannerNeedsOtherEntries(t *testing.T) {
	tt, m := bannerRig(t, entries(here))
	m.Stream.Set(state.Reconnecting)
	tt.Advance(11 * time.Second)
	if tt.HasText(bannerText) {
		t.Errorf("offers no entry but this one: %q", tt.Texts())
	}
	m.Stream.Set(state.Connecting)
	m.Entries.Set(entries(here, "https://hub-b.example.net"))
	tt.Advance(30 * time.Second)
	if tt.HasText(bannerText) {
		t.Errorf("shows while connecting: %q", tt.Texts())
	}
}
