package live

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"strings"
	"testing"

	"github.com/diamondburned/arikawa/v3/api"
	"github.com/diamondburned/arikawa/v3/utils/sendpart"
)

// Discord finds the file a note is about by the name of its part.
func TestNotedMessage(t *testing.T) {
	msg := notedMessage{
		api.SendMessageData{Content: "tea", Files: []sendpart.File{{Name: "cup.png", Reader: strings.NewReader("png")}}},
		[]fileNote{{ID: "0", Filename: "cup.png", Description: "a cup"}},
	}
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	if err := msg.WriteMultipart(form); err != nil {
		t.Fatal(err)
	}
	form.Close()
	got, err := multipart.NewReader(&body, form.Boundary()).ReadForm(1 << 20)
	if err != nil {
		t.Fatal(err)
	}
	if f := got.File["files[0]"]; len(f) != 1 || f[0].Filename != "cup.png" || f[0].Size != 3 {
		t.Errorf("the files are %v", got.File)
	}
	var sent struct {
		Content     string
		Attachments []fileNote
	}
	if err := json.Unmarshal([]byte(got.Value["payload_json"][0]), &sent); err != nil {
		t.Fatal(err)
	}
	if sent.Content != "tea" || len(sent.Attachments) != 1 || sent.Attachments[0] != msg.Attachments[0] {
		t.Errorf("sent %+v", sent)
	}
}
