package lanmedia

import (
	"context"
	"encoding/binary"
	"slices"
	"testing"
	"time"
)

func TestRecordingMonthProbeRequestsCalendarOnly(t *testing.T) {
	month := time.Date(2024, time.February, 1, 0, 0, 0, 0, time.UTC)
	p := &recordingMonthProbe{month: month, ready: make(chan struct{}), reply: make(chan nativeReply, 1)}
	var days []int
	p.report = func(result []int) { days = result }
	ready := nativeTestReply(mediaAudioInfoRequest, mediaAudioInfoCommand, make([]byte, 24))
	for i, value := range []uint32{0, 1, 129, 3, 1, 0} {
		binary.LittleEndian.PutUint32(ready[20+i*4:], value)
	}
	p.observe(ready)
	startup := make(chan struct{})
	close(startup)
	key := []byte("0123456789abcdef")
	count := 0
	write := func(packet []byte) (int, error) {
		count++
		kcp, err := verifyAndStripDatagramHMAC(packet, key)
		if err != nil {
			t.Fatal(err)
		}
		body, err := decryptSegmentCBC(kcp[kcpHeaderLength:], key)
		if err != nil {
			t.Fatal(err)
		}
		want := []uint32{mediaStartMagic, recordingMonthRequest, 0, 3, 16, 0, 2024, 2, 0}
		if len(body) != len(want)*4 {
			t.Fatalf("unexpected calendar request size %d", len(body))
		}
		for i, value := range want {
			if binary.LittleEndian.Uint32(body[i*4:]) != value {
				t.Fatalf("calendar request word %d does not match", i)
			}
		}
		result := make([]byte, 16)
		binary.LittleEndian.PutUint32(result[12:], 1<<1|1<<29)
		p.observe(nativeTestReply(recordingMonthRequest+1, recordingMonthCommand, result))
		p.observe(nativeTestReply(recordingMonthRequest, recordingMonthCommand, result))
		return len(packet), nil
	}
	if err := p.run(context.Background(), startup, write, key, 6); err != nil {
		t.Fatal(err)
	}
	if count != 1 || !slices.Equal(days, []int{1, 29}) {
		t.Fatalf("expected one query and days [1 29], got %d and %v", count, days)
	}
}

func nativeTestReply(id uint32, command uint16, data []byte) []byte {
	packet := make([]byte, 20+len(data))
	binary.LittleEndian.PutUint32(packet, mediaStartMagic)
	binary.LittleEndian.PutUint32(packet[4:], id)
	binary.LittleEndian.PutUint32(packet[8:], 1)
	binary.LittleEndian.PutUint16(packet[12:], command)
	binary.LittleEndian.PutUint32(packet[16:], uint32(len(data)))
	copy(packet[20:], data)
	return packet
}

func TestRecordingCalendarRejectsMalformedResponse(t *testing.T) {
	month := time.Date(2025, time.February, 1, 0, 0, 0, 0, time.UTC)
	if _, err := recordingDays(month, make([]byte, 15)); err == nil {
		t.Fatal("accepted truncated response")
	}
	target := make([]byte, 20)
	binary.LittleEndian.PutUint32(target[12:], 1<<3|1<<17)
	binary.LittleEndian.PutUint32(target[16:], 99)
	if days, err := recordingDays(month, target); err != nil || !slices.Equal(days, []int{3, 17}) {
		t.Fatalf("target-sized calendar did not decode recording days: %v, %v", days, err)
	}
	payload := make([]byte, 80)
	binary.LittleEndian.PutUint32(payload[76:], 1<<28)
	days, err := recordingDays(month, payload)
	if err != nil || !slices.Equal(days, []int{28}) {
		t.Fatalf("extended calendar did not return day 28: %v, %v", days, err)
	}
	binary.LittleEndian.PutUint32(payload[76:], 1<<29)
	if _, err := recordingDays(month, payload); err == nil {
		t.Fatal("accepted invalid calendar day")
	}
}
