package usage_test

// The behaviors of the usage page and of the quota ring, as the web's
// UsageView, RateLimits and QuotaRing have them, each one a test:
//
//  1. It opens on 7 days with the hub's totals: the key figures, the trend by
//     day, the share by agent and the tables by model and node.            TestShowsTheSummary
//  2. A range chosen asks for that span alone: 24 hours sets `since` to a
//     day ago, "全部" sets none, and the figures follow.                    TestRangeAsksForItsSpan
//  3. A node chosen in the filter asks for that node alone, and the figures
//     follow.                                                              TestNodeFilter
//  4. The agent filter lists the agents of every node once each, and a
//     choice asks for that agent alone.                                    TestAgentFilter
//  5. Asking again (刷新) asks the hub once more, and the same answer makes
//     nothing anew.                                                        TestReloadMakesNothingAnewForTheSameAnswer
//  6. The nodes that were offline are named in a note, until a filter leaves
//     them out.                                                            TestOfflineNodesAreNamed
//  7. With no turns the share and the tables say so, the trend is gone and
//     the export is disabled.                                              TestEmptySummary
//  8. Before the first answer a spinner shows instead of the figures.      TestLoadingShowsASpinner
//  9. Of two asks, the last is shown whatever the order the answers come.  TestOnlyTheLastAskIsShown
// 10. A failed ask is told in a toast and leaves the figures at zero.      TestFailedAskIsToldInAToast
// 11. Exporting saves the summary as a CSV named for the range and the day,
//     and says so.                                                         TestExportSavesTheCSV
// 12. The pricing dialog opens on the prices the hub holds, and Escape and
//     取消 close it.                                                        TestPricingDialogOpensAndCloses
// 13. 新增规则 adds a row of the starting prices, and its button deletes it. TestAddAndDeleteARule
// 14. Saving sends the custom prices, closes the dialog and asks the totals
//     again, and the dialog opens on what was saved.                       TestSavingSendsTheCustomPrices
// 15. A negative or malformed price is told, sends nothing and keeps the
//     dialog.                                                              TestInvalidPriceIsToldAndNothingIsSent
// 16. Each account shows as a card: whose it is and how old, its windows with
//     their usage and reset, its credits, and why its last ask failed.     TestAccountCards
// 17. Asking the limits again (刷新额度) asks every online node with refresh
//     and shows the new times.                                             TestRefreshingTheLimits
// 18. A node that fails the ask is told in a toast, and the button is free
//     again.                                                               TestFailedLimitsRefreshIsTold
// 19. Without any account the section is not there.                        TestNoAccountsNoSection
// 20. Limits told again for one account make that card anew alone.         TestOneAccountChangesOneCard
// 21. A narrow window puts the cards in a column, hides the words of the
//     bar's buttons and the IDE button.                                    TestNarrowWindow
// 22. Hovering a day of the trend tells its turns, tokens and cost.        TestDayTip
// 23. The IDE button goes to the IDE.                                      TestIDEButton
// 24. The quota ring draws a button of the accounts, tells every group on
//     hover, and marks the accounts that fail or run out.                  TestQuotaRing
// 25. Its popover lists the cards, goes to the usage page and refreshes.   TestQuotaRingPopover
// 26. It shows nothing while no account has a rolling window.              TestQuotaRingHidesWithoutAccounts
// 27. A lone day grows to the whole width of the trend, centered.          TestOneDayFillsTheTrend
// 28. A range chosen takes an agent's bar to its new length by gliding, in
//     the row it had.                                                      TestShareBarGlides
//
// The page reads no device setting: the web's UsageView takes none.

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"google.golang.org/protobuf/proto"

	"github.com/1molchuan/trizano/native/app/nav"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/toast"
	"github.com/1molchuan/trizano/native/app/usage"
	"github.com/1molchuan/trizano/native/fixture"
	"github.com/1molchuan/trizano/native/state"
	hubv1 "github.com/1molchuan/trizano/server/gen/trizano/hub/v1"
	"github.com/1molchuan/trizano/server/gen/trizano/hub/v1/hubv1connect"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
	"github.com/1molchuan/trizano/server/gen/trizano/node/v1/nodev1connect"
)

// TestMain keeps the store the views write in a directory of the tests'.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "usage-test")
	if err != nil {
		panic(err)
	}
	os.Setenv("XDG_CONFIG_HOME", dir)
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

// hubUsage records what the page asks of the hub's UsageService, and passes
// it on to the fixture's unless told to answer otherwise.
type hubUsage struct {
	hubv1connect.UsageServiceClient
	asked []*hubv1.GetUsageSummaryRequest
	set   []*hubv1.SetPricingRequest
	// err and empty make the next answers fail and say nothing.
	err   error
	empty bool
}

func (h *hubUsage) GetUsageSummary(ctx context.Context, req *hubv1.GetUsageSummaryRequest) (*hubv1.GetUsageSummaryResponse, error) {
	h.asked = append(h.asked, req)
	if h.err != nil {
		return nil, h.err
	}
	if h.empty {
		return &hubv1.GetUsageSummaryResponse{}, nil
	}
	return h.UsageServiceClient.GetUsageSummary(ctx, req)
}

func (h *hubUsage) SetPricing(ctx context.Context, req *hubv1.SetPricingRequest) (*hubv1.SetPricingResponse, error) {
	h.set = append(h.set, req)
	return h.UsageServiceClient.SetPricing(ctx, req)
}

// nodeUsage records the asks for limits of a node, and fails them when err
// is set.
type nodeUsage struct {
	nodev1connect.UsageServiceClient
	id    string
	asked *[]string
	err   error
}

func (n nodeUsage) GetRateLimits(ctx context.Context, req *nodev1.GetRateLimitsRequest) (*nodev1.GetRateLimitsResponse, error) {
	if req.Refresh {
		*n.asked = append(*n.asked, n.id)
	}
	if n.err != nil {
		return nil, n.err
	}
	return n.UsageServiceClient.GetRateLimits(ctx, req)
}

// acts is the fixture's actions with the usage clients of the tests, and,
// when lazy, a scope whose calls wait until the test runs them.
type acts struct {
	state.Actions
	hub     *hubUsage
	limits  []string
	limitsE error
	lazy    *lazyScope
}

func (a *acts) Hub() *state.HubClients {
	c := a.Actions.Hub()
	c.Usage = a.hub
	return c
}

func (a *acts) Node(id string) *state.NodeClients {
	c := a.Actions.Node(id)
	c.Usage = nodeUsage{c.Usage, id, &a.limits, a.limitsE}
	return c
}

func (a *acts) Scope() state.Scope {
	if a.lazy != nil {
		return a.lazy
	}
	return a.Actions.Scope()
}

// call is an RPC a lazy scope holds.
type call struct {
	fn        func(context.Context) error
	done      func(error)
	cancelled bool
}

// lazyScope holds the calls it is given until run is called with one.
type lazyScope struct {
	state.Scope
	calls []*call
}

func (l *lazyScope) Do(fn func(context.Context) error, done func(error)) func() {
	c := &call{fn: fn, done: done}
	l.calls = append(l.calls, c)
	return func() { c.cancelled = true }
}

// run does call i as the scope would: not once it was cancelled.
func (l *lazyScope) run(i int) {
	if c := l.calls[i]; !c.cancelled {
		err := c.fn(context.Background())
		c.done(err)
	}
}

type saved struct {
	name string
	data string
}

type env struct {
	tt    *ui.Tester
	m     *state.App
	n     *nav.Nav
	act   *acts
	saved []saved
}

// setup shows the usage page over the sample data in a window w wide.
func setup(t *testing.T, w float32, opts ...func(*acts)) *env {
	e := &env{act: &acts{}}
	for _, o := range opts {
		o(e.act)
	}
	tt := ui.NewTester(func() {
		theme.Use()
		e.m, e.n = state.New(), nav.Use()
		e.act.Actions = fixture.NewInstant(e.m)
		e.act.hub = &hubUsage{UsageServiceClient: e.act.Actions.Hub().Usage}
		e.n.View(func() {
			ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
				usage.View(e.m, e.act, usage.Hooks{Trigger: func() {}, Save: func(name string, data []byte) error {
					e.saved = append(e.saved, saved{name, string(data)})
					return nil
				}})
			})
		})
		toast.Viewport()
		toast.Host()
	}, w, 1500)
	tt.SetLocale(theme.Locale)
	t.Cleanup(tt.Close)
	tt.Advance(time.Second)
	e.tt = tt
	return e
}

func (e *env) click(t *testing.T, label string) {
	t.Helper()
	if err := e.tt.Click(label); err != nil {
		t.Fatal(err)
	}
}

// shows fails the test unless every text is on the page.
func (e *env) shows(t *testing.T, texts ...string) {
	t.Helper()
	for _, want := range texts {
		if !e.tt.HasText(want) {
			t.Errorf("no %q in %q", want, e.tt.Texts())
		}
	}
}

// hides fails the test if a text is on the page.
func (e *env) hides(t *testing.T, texts ...string) {
	t.Helper()
	for _, bad := range texts {
		if e.tt.HasText(bad) {
			t.Errorf("%q is shown, in %q", bad, e.tt.Texts())
		}
	}
}

func TestShowsTheSummary(t *testing.T) {
	e := setup(t, 1200)
	e.shows(t, "多智能体用量统计", "$13.42", "共 48 轮对话", "2.42M", "入 2.31M · 出 110.5k", "35%", "命中 812.0k", "79.7 tok/s", "纯输出阶段吞吐",
		"每日趋势", "悬停查看明细", "各智能体占比", "Codex", "17 轮", "981.1k tok", "缓存 34%", "105.9 tok/s", "$7.42", "$0.0040",
		"按模型明细", "gpt-5.5-mini", "claude-opus-5-5", "按机器节点明细", "VPS", "Mac mini")
	if len(e.act.hub.asked) != 1 {
		t.Fatalf("asked %d times", len(e.act.hub.asked))
	}
	if req := e.act.hub.asked[0]; req.Since == nil || req.NodeId != "" || req.Agent != "" || time.Since(req.Since.AsTime().Add(7*24*time.Hour)) > time.Minute {
		t.Errorf("asked %v", req)
	}
	if u := e.tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked reads: %v", u)
	}
}

func TestRangeAsksForItsSpan(t *testing.T) {
	e := setup(t, 1200)
	e.click(t, "24 小时")
	req := e.act.hub.asked[len(e.act.hub.asked)-1]
	if d := time.Since(req.Since.AsTime()); d < 24*time.Hour || d > 24*time.Hour+time.Minute {
		t.Errorf("since %v ago", d)
	}
	e.shows(t, "共 10 轮对话", "$2.15")
	e.hides(t, "$13.42")
	e.click(t, "全部")
	if req := e.act.hub.asked[len(e.act.hub.asked)-1]; req.Since != nil {
		t.Errorf("all asked since %v", req.Since)
	}
	e.shows(t, "$13.42")
}

func TestNodeFilter(t *testing.T) {
	e := setup(t, 1200)
	e.click(t, "按节点筛选")
	e.shows(t, "全部节点")
	e.click(t, "VPS")
	if req := e.act.hub.asked[len(e.act.hub.asked)-1]; req.NodeId != "vps" {
		t.Errorf("asked %v", req)
	}
	e.shows(t, "共 22 轮对话", "$7.08")
}

func TestAgentFilter(t *testing.T) {
	e := setup(t, 1200)
	e.click(t, "按智能体筛选")
	// Claude Code is the agent of two nodes, listed once.
	var options []string
	for _, a := range e.tt.AccessAll() {
		if a.Role == ui.RoleListItem {
			options = append(options, a.Name)
		}
	}
	if got := strings.Join(options, ","); got != "全部智能体,Claude Code,Codex,Antigravity,OpenCode" {
		t.Errorf("options %q", got)
	}
	e.click(t, "OpenCode")
	if req := e.act.hub.asked[len(e.act.hub.asked)-1]; req.Agent != "opencode" {
		t.Errorf("asked %v", req)
	}
	e.shows(t, "共 3 轮对话")
}

func TestReloadMakesNothingAnewForTheSameAnswer(t *testing.T) {
	e := setup(t, 1200)
	before, asked := e.tt.Stats(), len(e.act.hub.asked)
	e.click(t, "刷新")
	if len(e.act.hub.asked) != asked+1 {
		t.Errorf("asked %d times, not %d", len(e.act.hub.asked), asked+1)
	}
	if made := e.tt.Stats().Made - before.Made; made != 0 {
		t.Errorf("made %d nodes", made)
	}
}

func TestOfflineNodesAreNamed(t *testing.T) {
	e := setup(t, 1200)
	e.shows(t, "离线节点暂未计入本次汇总：家里电脑")
	e.click(t, "按节点筛选")
	e.click(t, "VPS")
	e.hides(t, "离线节点暂未计入本次汇总")
}

func TestEmptySummary(t *testing.T) {
	e := setup(t, 1200)
	e.act.hub.empty = true
	e.click(t, "刷新")
	e.shows(t, "所选时间范围内暂无用量记录", "暂无数据", "$0.00", "共 0 轮对话", "—")
	e.hides(t, "每日趋势")
	if a, ok := e.tt.AccessByRole(ui.RoleButton, "导出 CSV"); !ok || !a.Disabled {
		t.Errorf("export: %+v", a)
	}
}

func TestLoadingShowsASpinner(t *testing.T) {
	lazy := &lazyScope{}
	e := setup(t, 1200, func(a *acts) { a.lazy = lazy })
	if _, ok := e.tt.Find("Loading"); !ok || e.tt.HasText("总花费") {
		t.Fatalf("before the answer: %q", e.tt.Texts())
	}
	lazy.run(0)
	e.tt.Frame()
	if _, ok := e.tt.Find("Loading"); ok || !e.tt.HasText("总花费") {
		t.Fatalf("after the answer: %q", e.tt.Texts())
	}
}

func TestOnlyTheLastAskIsShown(t *testing.T) {
	lazy := &lazyScope{}
	e := setup(t, 1200, func(a *acts) { a.lazy = lazy })
	e.click(t, "24 小时")
	// The ask of 7 days is called off by the ask of 24 hours: it never shows.
	lazy.run(1)
	lazy.run(0)
	e.tt.Frame()
	e.shows(t, "共 10 轮对话")
	e.hides(t, "共 48 轮对话")
}

func TestFailedAskIsToldInAToast(t *testing.T) {
	e := setup(t, 1200)
	e.act.hub.err = connect.NewError(connect.CodeUnavailable, "hub 暂时不可用")
	e.click(t, "刷新")
	e.shows(t, "无法加载用量统计", "hub 暂时不可用")
}

func TestExportSavesTheCSV(t *testing.T) {
	e := setup(t, 1200)
	e.click(t, "导出 CSV")
	if len(e.saved) != 1 {
		t.Fatalf("saved %d files", len(e.saved))
	}
	f := e.saved[0]
	if want := "trizano-usage-7d-" + time.Now().Format("2006-01-02") + ".csv"; f.name != want {
		t.Errorf("named %q, want %q", f.name, want)
	}
	if !strings.HasPrefix(f.data, "\uFEFF维度,标识,名称,轮次") || !strings.Contains(f.data, "agent,claude,Claude Code,26,") || !strings.Contains(f.data, "\nday,") {
		t.Errorf("data %q", f.data)
	}
	e.shows(t, "已导出 CSV", f.name)
}

func TestPricingDialogOpensAndCloses(t *testing.T) {
	e := setup(t, 1200)
	e.click(t, "自定义价格")
	e.shows(t, "模型单价配置（USD / 1M Tokens）", "系统内置常见主流模型离线价格快照", "自定义覆盖规则", "当前使用内置价格快照。", "内置价格快照参考", "claude-opus", "$15", "$1.25", "$0.125")
	e.tt.Key(0, ui.KeyEscape)
	e.hides(t, "模型单价配置")
	e.click(t, "自定义价格")
	e.click(t, "取消")
	e.hides(t, "模型单价配置")
}

// find is where the element of a label or a text is.
func (e *env) find(t *testing.T, label string) ui.Rect {
	t.Helper()
	r, ok := e.tt.Find(label)
	if !ok {
		t.Fatalf("no %q", label)
	}
	return r
}

// field is the nth field named label of the dialog.
func (e *env) field(t *testing.T, label string, n int) ui.AccessInfo {
	t.Helper()
	var found []ui.AccessInfo
	for _, a := range e.tt.AccessAll() {
		if a.Role == ui.RoleTextField && a.Name == label {
			found = append(found, a)
		}
	}
	if n >= len(found) {
		t.Fatalf("%d fields %q, none at %d", len(found), label, n)
	}
	return found[n]
}

func TestAddAndDeleteARule(t *testing.T) {
	e := setup(t, 1200)
	e.click(t, "自定义价格")
	e.click(t, "新增规则")
	e.hides(t, "当前使用内置价格快照。")
	e.shows(t, "模型前缀", "输入 ($/1M)", "输出 ($/1M)", "缓存读", "缓存写")
	for label, want := range map[string]string{"输入单价 ($/1M)": "3", "输出单价 ($/1M)": "15", "缓存读取单价 ($/1M)": "0.3", "缓存写入单价 ($/1M)": "3.75", "模型前缀，如 gpt-5": ""} {
		if got := e.field(t, label, 0).Value; got != want {
			t.Errorf("%s starts at %q, not %q", label, got, want)
		}
	}
	e.click(t, "删除规则")
	e.shows(t, "当前使用内置价格快照。")
}

func TestSavingSendsTheCustomPrices(t *testing.T) {
	e := setup(t, 1200)
	e.click(t, "自定义价格")
	e.click(t, "新增规则")
	if err := e.tt.Focus("模型前缀，如 gpt-5"); err != nil {
		t.Fatal(err)
	}
	e.tt.Type("gpt-5")
	asked := len(e.act.hub.asked)
	e.click(t, "保存覆盖")
	if len(e.act.hub.set) != 1 || len(e.act.hub.set[0].CustomPrices) != 1 {
		t.Fatalf("set %v", e.act.hub.set)
	}
	want := &hubv1.ModelPrice{ModelPattern: "gpt-5", InputPerMillion: 3, OutputPerMillion: 15, CacheReadPerMillion: 0.3, CacheWritePerMillion: 3.75, Custom: true}
	if got := e.act.hub.set[0].CustomPrices[0]; !proto.Equal(got, want) {
		t.Errorf("sent %v, want %v", got, want)
	}
	e.shows(t, "已更新模型价格覆盖")
	e.hides(t, "模型单价配置")
	if len(e.act.hub.asked) != asked+1 {
		t.Errorf("asked the totals %d times more", len(e.act.hub.asked)-asked)
	}
	// Opened again, the dialog holds the rule saved.
	e.click(t, "自定义价格")
	if got := e.field(t, "模型前缀，如 gpt-5", 0).Value; got != "gpt-5" {
		t.Errorf("the rule reads %q", got)
	}
	e.hides(t, "当前使用内置价格快照。")
}

func TestInvalidPriceIsToldAndNothingIsSent(t *testing.T) {
	e := setup(t, 1200)
	e.click(t, "自定义价格")
	e.click(t, "新增规则")
	if err := e.tt.Focus("模型前缀，如 gpt-5"); err != nil {
		t.Fatal(err)
	}
	e.tt.Type("o3")
	if err := e.tt.Focus("输出单价 ($/1M)"); err != nil {
		t.Fatal(err)
	}
	e.tt.Command("selectAll")
	e.tt.Type("-1.5")
	e.click(t, "保存覆盖")
	if len(e.act.hub.set) != 0 {
		t.Errorf("sent %v", e.act.hub.set)
	}
	e.shows(t, "无法保存自定义价格", "「o3」的单价必须是不小于 0 的数字", "模型单价配置")
}

func TestAccountCards(t *testing.T) {
	e := setup(t, 1200)
	e.shows(t, "账号额度", "Claude · Mac mini", "Claude · VPS", "Codex · Mac mini", "Codex · VPS", "Antigravity · Mac mini",
		"me@example.com", "team@example.com", "dev@example.com",
		"5 小时", "每周", "42%", "86%", "64%", "Gemini Models · 每周", "Claude and GPT models · 每周", "100%",
		"额外额度", "$12.40", "登录已过期，请重新登录", "刚刚", "3 小时前", "1 天前", "26 分钟前")
	// The usage of 80% or more warns: a texts' color is what a pixel shows.
	if u := e.tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked reads: %v", u)
	}
}

func TestRefreshingTheLimits(t *testing.T) {
	e := setup(t, 1200)
	e.shows(t, "3 小时前")
	e.click(t, "刷新额度")
	if got := strings.Join(e.act.limits, ","); got != "mac-mini,vps" {
		t.Errorf("asked %q: the nodes online, and each with refresh", got)
	}
	e.hides(t, "3 小时前", "26 分钟前")
	if a, ok := e.tt.AccessByRole(ui.RoleButton, "刷新额度"); !ok || a.Disabled {
		t.Errorf("the button: %+v", a)
	}
}

func TestFailedLimitsRefreshIsTold(t *testing.T) {
	e := setup(t, 1200, func(a *acts) { a.limitsE = connect.NewError(connect.CodeInternal, "智能体没有回应") })
	e.click(t, "刷新额度")
	e.shows(t, "无法刷新额度", "智能体没有回应")
	if a, ok := e.tt.AccessByRole(ui.RoleButton, "刷新额度"); !ok || a.Disabled {
		t.Errorf("the button: %+v", a)
	}
}

func TestNoAccountsNoSection(t *testing.T) {
	e := setup(t, 1200)
	for _, n := range e.m.Nodes.Peek() {
		n.RateLimits.Set(map[string]*nodev1.AgentRateLimits{})
	}
	e.tt.Frame()
	e.hides(t, "账号额度", "刷新额度")
	e.shows(t, "总花费")
}

func TestOneAccountChangesOneCard(t *testing.T) {
	e := setup(t, 1200)
	vps := e.m.Nodes.Peek()[1]
	changed := vps.RateLimits.Peek()["claude"]
	// All five cards, made anew, cost what the first showing did.
	all := e.tt.Stats().Made
	next := proto.Clone(changed).(*nodev1.AgentRateLimits)
	next.Windows[0].UsedPercent = 91
	before := e.tt.Stats()
	vps.RateLimits.Set(map[string]*nodev1.AgentRateLimits{"claude": next, "codex": vps.RateLimits.Peek()["codex"]})
	e.tt.Frame()
	e.shows(t, "91%")
	e.hides(t, "86%")
	if made := e.tt.Stats().Made - before.Made; made == 0 || made > all/6 {
		t.Errorf("made %d nodes, the whole page %d", made, all)
	}
}

func TestNarrowWindow(t *testing.T) {
	wide, narrow := setup(t, 1200), setup(t, 390)
	// The bar's buttons show their words from sm and the IDE button from md;
	// the cards go two to a row from md.
	for _, w := range []string{"自定义价格", "导出 CSV"} {
		a, b := wide.find(t, w), narrow.find(t, w)
		if a.W < 60 || b.W > 32 {
			t.Errorf("%s is %v wide, and %v narrow", w, a.W, b.W)
		}
	}
	if _, ok := wide.tt.Find("IDE"); !ok {
		t.Errorf("wide: no IDE button")
	}
	if _, ok := narrow.tt.Find("IDE"); ok {
		t.Errorf("narrow shows the IDE button")
	}
	if wide.find(t, "me@example.com").X == wide.find(t, "Codex").X {
		t.Errorf("wide: the cards are in a column")
	}
	if narrow.find(t, "me@example.com").X != narrow.find(t, "Codex").X {
		t.Errorf("narrow: the cards are side by side")
	}
}

func TestDayTip(t *testing.T) {
	e := setup(t, 1200)
	today := time.Now().Format("2006-01-02")
	if err := e.tt.Hover(today); err != nil {
		t.Fatal(err)
	}
	e.tt.Advance(time.Second)
	e.shows(t, "10 轮 · 68.6k tokens · $2.15")
}

func TestOneDayFillsTheTrend(t *testing.T) {
	e := setup(t, 1200)
	e.click(t, "24 小时")
	day := e.find(t, time.Now().Format("2006-01-02"))
	// The card is 1024 wide at most, less its padding: the day has all of it.
	if day.W < 900 {
		t.Errorf("the day is %v wide", day.W)
	}
}

func TestShareBarGlides(t *testing.T) {
	e := setup(t, 1200)
	e.tt.Advance(time.Second)
	row := e.find(t, "Codex")
	e.click(t, "24 小时")
	if !e.tt.Animating() {
		t.Error("the bars jumped")
	}
	e.tt.Advance(time.Second)
	if e.tt.Animating() {
		t.Error("the bars never settled")
	}
	if now := e.find(t, "Codex"); now.Y != row.Y {
		t.Errorf("the row moved from %v to %v", row, now)
	}
}

func TestIDEButton(t *testing.T) {
	e := setup(t, 1200)
	e.click(t, "IDE")
	if got := e.n.Current().String(); got != "/ide" {
		t.Errorf("at %q", got)
	}
}

// ring shows the quota ring over the sample data, size 26, in a window w
// wide.
func ring(t *testing.T, w float32, opts ...func(*acts)) *env {
	e := &env{act: &acts{}}
	for _, o := range opts {
		o(e.act)
	}
	tt := ui.NewTester(func() {
		theme.Use()
		e.m, e.n = state.New(), nav.Use()
		e.act.Actions = fixture.NewInstant(e.m)
		e.n.View(func() {
			ui.Row().Style(s.Width(s.Fill), s.Padding(20), s.Justify(s.End)).Children(func() {
				usage.QuotaRing(e.m, e.act, usage.RingOptions{Size: 26, Side: ui.SideBottom, Align: s.End})
			})
		})
		toast.Viewport()
	}, w, 700)
	tt.SetLocale(theme.Locale)
	t.Cleanup(tt.Close)
	tt.Advance(time.Second)
	e.tt = tt
	return e
}

func TestQuotaRing(t *testing.T) {
	e := ring(t, 800)
	if _, ok := e.tt.Find("查看账号额度"); !ok {
		t.Fatal("no ring")
	}
	// Five accounts: three rings, and the two left out counted. The Codex of
	// the VPS failed its last ask, which is red.
	e.shows(t, "+2", "额度告警")
	if err := e.tt.Hover("查看账号额度"); err != nil {
		t.Fatal(err)
	}
	e.tt.Advance(time.Second)
	// Every group of every account: a named account's, an unnamed one's, and
	// the groups of one with several.
	e.shows(t, "me@example.com", "Claude", "Codex", "dev@example.com · Gemini Models", "dev@example.com · Claude and GPT models", "86%", "100%")
	if u := e.tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked reads: %v", u)
	}
}

func TestQuotaRingPopover(t *testing.T) {
	e := ring(t, 800)
	e.click(t, "查看账号额度")
	e.shows(t, "账号额度", "用量统计", "Claude · Mac mini", "Codex · VPS", "$12.40")
	e.shows(t, "3 小时前")
	e.click(t, "刷新额度")
	e.hides(t, "3 小时前")
	e.click(t, "用量统计")
	if got := e.n.Current().String(); got != "/usage" {
		t.Errorf("at %q", got)
	}
	e.hides(t, "Claude · Mac mini")
}

func TestQuotaRingHidesWithoutAccounts(t *testing.T) {
	e := ring(t, 800)
	for _, n := range e.m.Nodes.Peek() {
		n.RateLimits.Set(map[string]*nodev1.AgentRateLimits{})
	}
	e.tt.Frame()
	if _, ok := e.tt.Find("查看账号额度"); ok {
		t.Error("the ring shows without accounts")
	}
}
