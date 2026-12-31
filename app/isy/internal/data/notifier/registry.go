package notifier

import "github.com/atreus-go/app/isy/internal/biz"

// NewDefaultRegistry registers built-in delivery channels.
// To add a new channel (e.g. wecom, dingtalk, email, telegram), implement
// biz.ChannelNotifier in a new file and add one registry.Register(...) line here.
func NewDefaultRegistry() *biz.NotifierRegistry {
	reg := biz.NewNotifierRegistry()
	reg.Register(NewInAppNotifier())
	reg.Register(NewFeishuNotifier())
	return reg
}
