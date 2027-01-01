package live

import (
	"encoding/binary"
	"testing"
	"time"
)

// A status is written into its part of the settings, and what else the
// part has stays as it was.
func TestStatusPart(t *testing.T) {
	// The status there is until some time, and after it a custom status
	// and whether the game shows.
	old := dataField(protoStatus, dataField(1, []byte("dnd")))
	custom := dataField(2, dataField(1, []byte("Making tea")))
	old = append(append(old, custom...), boolField(3, true)...)
	old = append(old, binary.LittleEndian.AppendUint64([]byte{protoStatusExpires<<3 | 1}, 12345)...)

	now := time.UnixMilli(1767225600000)
	part, err := statusPart(old, "idle", now, now.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if got := string(protoPart(protoPart(part, protoStatus), 1)); got != "idle" {
		t.Errorf("the status is %q", got)
	}
	if got := string(protoPart(protoPart(part, 2), 1)); got != "Making tea" {
		t.Errorf("the custom status became %q", got)
	}
	if !protoBool(part, 3, false) {
		t.Error("the game does not show any more")
	}
	if got := binary.LittleEndian.Uint64(protoPart(part, protoStatusExpires)); got != uint64(now.Add(time.Hour).UnixMilli()) {
		t.Errorf("it ends at %d", got)
	}
	if got, _ := protoNumber(protoPart(part, protoStatusCreated), 1); got != uint64(now.UnixMilli()) {
		t.Errorf("it is from %d", got)
	}
	if part, err = statusPart(part, "online", now, time.Time{}); err != nil {
		t.Fatal(err)
	}
	if protoPart(part, protoStatusExpires) != nil {
		t.Error("one for good ends")
	}
}
