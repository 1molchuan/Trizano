// Package notify drives notification channel plugins, evaluates session
// notification rules, maintains the route table and handles NotifyService RPCs
// (docs/plans/notify-channels.md §10).
package notify

import (
	hubv1 "github.com/1molchuan/trizano/server/gen/trizano/hub/v1"
	"github.com/1molchuan/trizano/server/notify/plugin"
)

// MaxBody is how many runes of detail a notice carries at most; the hub cuts
// longer text, keeping its head and tail, so plugins never split.
const MaxBody = 1000

func pluginKind(k hubv1.NoticeKind) string {
	switch k {
	case hubv1.NoticeKind_NOTICE_KIND_INPUT:
		return plugin.KindInput
	case hubv1.NoticeKind_NOTICE_KIND_COMPLETED:
		return plugin.KindCompleted
	case hubv1.NoticeKind_NOTICE_KIND_FAILED:
		return plugin.KindFailed
	default:
		return ""
	}
}

func protoKind(k string) hubv1.NoticeKind {
	switch k {
	case plugin.KindInput:
		return hubv1.NoticeKind_NOTICE_KIND_INPUT
	case plugin.KindCompleted:
		return hubv1.NoticeKind_NOTICE_KIND_COMPLETED
	case plugin.KindFailed:
		return hubv1.NoticeKind_NOTICE_KIND_FAILED
	default:
		return hubv1.NoticeKind_NOTICE_KIND_UNSPECIFIED
	}
}
