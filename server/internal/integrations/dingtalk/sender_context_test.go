package dingtalk

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/multica-ai/multica/server/internal/integrations/channel/engine"
	"github.com/multica-ai/multica/server/pkg/protocol"
)

func TestDingTalkCallbackCarriesSenderThroughBothChatWritePaths(t *testing.T) {
	for _, conversationType := range []string{convTypeP2P, convTypeGroup} {
		t.Run(conversationType, func(t *testing.T) {
			var cb botCallbackData
			if err := json.Unmarshal([]byte(`{
				"conversationType":"`+conversationType+`","conversationId":"test-chat","isInAtList":true,
				"msgId":"turn-1","msgtype":"text","senderStaffId":"staff-1","senderId":"opaque-1",
				"senderNick":"张三","senderCorpId":"org-1","isAdmin":true,
				"sessionWebhook":"https://example.invalid/secret",
				"text":{"content":"hello","isReplyMsg":true,"repliedMsg":{"msgId":"other","senderNick":"quoted author"}}
			}`), &cb); err != nil {
				t.Fatal(err)
			}
			msg, ok := inboundFromCallback(&cb, "bot-key")
			if !ok || !msg.AddressedToBot || msg.Source.SenderID != "staff-1" {
				t.Fatalf("callback did not route as before: %+v", msg)
			}
			capture := &captureChatSession{}
			binder := &sessionBinder{session: capture}
			if _, err := binder.AppendMessage(t.Context(), engine.AppendParams{Message: msg}); err != nil {
				t.Fatal(err)
			}
			if _, err := binder.StartSession(t.Context(), engine.StartSessionParams{Message: msg, PersistMessage: true}); err != nil {
				t.Fatal(err)
			}
			for _, payload := range [][]byte{capture.append.ChannelSenderContext, capture.start.ChannelSenderContext} {
				var got protocol.ChannelSenderContext
				want := protocol.ChannelSenderContext{Channel: "dingtalk", SenderNick: "张三", SenderID: "opaque-1", SenderStaffID: "staff-1", SenderCorpID: "org-1"}
				if err := json.Unmarshal(payload, &got); err != nil || got != want {
					t.Fatalf("sender = %+v, error = %v, want %+v", got, err, want)
				}
				for _, forbidden := range []string{"secret", "isAdmin", "quoted author", "bot-key"} {
					if strings.Contains(string(payload), forbidden) {
						t.Errorf("sender context included %q", forbidden)
					}
				}
			}
			if capture.append.Body != msg.Text || capture.start.Body != msg.Text {
				t.Fatal("persister changed the original message")
			}
		})
	}
}

func TestDingTalkInvalidOptionalSenderFieldsDoNotBlockDelivery(t *testing.T) {
	var cb botCallbackData
	if err := json.Unmarshal([]byte(`{"senderStaffId":"staff-1","senderNick":{},"senderId":3,"senderCorpId":"`+
		strings.Repeat("x", 513)+`","msgtype":"text","text":{"content":"hello"}}`), &cb); err != nil {
		t.Fatal(err)
	}
	msg, ok := inboundFromCallback(&cb, "bot-key")
	if !ok {
		t.Fatal("optional sender metadata must not block a valid callback")
	}
	var got protocol.ChannelSenderContext
	if err := json.Unmarshal(agentSenderContext(msg), &got); err != nil {
		t.Fatal(err)
	}
	if want := (protocol.ChannelSenderContext{Channel: "dingtalk", SenderStaffID: "staff-1"}); got != want {
		t.Fatalf("sender = %+v, want %+v", got, want)
	}
}
