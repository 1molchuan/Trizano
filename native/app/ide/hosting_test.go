package ide

// The source control view's "更多操作" menu offers the page that opens a pull
// request of the branch on the platform that hosts the repository, while there
// is one: the sample's branch has an upstream, and is not the default one.
//
//  1. On GitHub it is "在 GitHub 上新建拉取请求…", which opens the compare page
//     of the branch into main. TestPullRequestFromTheMoreMenu
//  2. A remote of no known platform, none, or a node too old to say offer none.
//     TestNoPullRequestWithoutAPlatform

import (
	"testing"

	"github.com/1molchuan/trizano/native/fixture"
)

func TestPullRequestFromTheMoreMenu(t *testing.T) {
	r := newRig(t, 1200, 800)
	r.openProject()
	r.click("源代码管理")
	r.click("更多操作")
	r.click("在 GitHub 上新建拉取请求…")
	urls := r.tt.OpenedURLs()
	if len(urls) != 1 || urls[0] != "https://github.com/acme/trizano/compare/main...feat/native?expand=1" {
		t.Fatalf("opened %q", urls)
	}
}

func TestNoPullRequestWithoutAPlatform(t *testing.T) {
	for _, mode := range []fixture.Hosting{fixture.HostingUnknown, fixture.HostingNone, fixture.HostingOldNode} {
		r := newRig(t, 1200, 800)
		fixture.SetGitHosting(r.act, mode)
		r.openProject()
		r.click("源代码管理")
		r.click("更多操作")
		r.has("恢复已丢弃的文件…", true)
		r.has("新建拉取请求", false)
	}
}
