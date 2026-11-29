package agent

import (
	"context"
	"math/rand/v2"
	"time"
)

// Demo is the model the app uses until it is configured: it streams a fixed
// reply that shows what the conversation view can render. Reply is the text
// it streams, so the app can say it in its language; empty uses the
// built-in demo.
type Demo struct{ Reply string }

// text is the reply this demo streams.
func (d Demo) text() string {
	if d.Reply != "" {
		return d.Reply
	}
	return demoReply
}

// Stream streams the demo reply in chunks.
func (d Demo) Stream(ctx context.Context, messages []Message, tools []ToolDef) (<-chan Chunk, error) {
	text := d.text()
	ch := make(chan Chunk)
	go func() {
		defer close(ch)
		for i := 0; i < len(text); {
			n := min(len(text)-i, 2+rand.IntN(6))
			for n < len(text)-i && text[i+n]&0xC0 == 0x80 {
				n++
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(time.Duration(8+rand.IntN(24)) * time.Millisecond):
			}
			select {
			case <-ctx.Done():
				return
			case ch <- Chunk{Text: text[i : i+n]}:
			}
			i += n
		}
	}()
	return ch, nil
}

// demoReply stands in for the model until the app talks to one. It shows
// what the conversation view can render.
const demoReply = "### 本地演示\n\n" +
	"聊天界面已经跑通，但还没有接入模型，所以这条回复由本地生成。\n\n" +
	"- 左侧可以新建、切换会话\n" +
	"- 消息列表会跟随最新回复滚动\n" +
	"- 回复支持 **Markdown**、代码块和表格\n\n" +
	"```go\nfunc main() {\n\tfmt.Println(\"hello, 灵珠\")\n}\n```\n\n" +
	"| 能力 | 状态 |\n|---|:-:|\n| 会话管理 | 已完成 |\n| 流式回复 | 已完成 |\n| 模型接入 | 进行中 |\n\n" +
	"在左下角的「设置」里填写服务地址、模型和 API Key，就会改为请求真实模型。"
