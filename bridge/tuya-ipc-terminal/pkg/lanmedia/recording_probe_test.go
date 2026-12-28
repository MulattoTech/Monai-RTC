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

func TestLiveCalendarCorrelatesMonthsAndClipsWithoutClosingSession(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	started := make(chan struct{})
	close(started)
	ready := make(chan struct{})
	close(ready)
	key := []byte("0123456789abcdef")
	calendar := &recordingCalendar{ctx: ctx, startupDone: started, ready: ready, key: key,
		sequence: 6, request: recordingMonthRequest}
	count := 0
	clipDay := time.Date(2026, time.April, 9, 0, 0, 0, 0, time.UTC)
	calendar.write = func(packet []byte) (int, error) {
		kcp, err := verifyAndStripDatagramHMAC(packet, key)
		if err != nil {
			t.Fatal(err)
		}
		body, err := decryptSegmentCBC(kcp[kcpHeaderLength:], key)
		if err != nil {
			t.Fatal(err)
		}
		request := binary.LittleEndian.Uint32(body[4:])
		month := binary.LittleEndian.Uint32(body[28:])
		if request != recordingMonthRequest+uint32(count) ||
			binary.LittleEndian.Uint32(kcp[12:]) != 6+uint32(count) || month != 2+uint32(count) {
			t.Fatalf("invalid request sequence/id/month: %d/%d/%d", binary.LittleEndian.Uint32(kcp[12:]), request, month)
		}
		command := binary.LittleEndian.Uint32(body[12:])
		day := binary.LittleEndian.Uint32(body[32:])
		result := make([]byte, 20)
		binary.LittleEndian.PutUint32(result[12:], 1<<month)
		variant := uint16(0)
		if count == 2 {
			variant = recordingClipVariant
			if day != 9 {
				t.Fatalf("clip request used day %d", day)
			}
			result = recordingClipFixture(clipDay)
		}
		if command != uint32(recordingMonthCommand)|uint32(variant)<<16 {
			t.Fatalf("unexpected recording command %#x", command)
		}
		calendar.observe(nativeTestReply(request-1, recordingMonthCommand, make([]byte, 20)))
		reply := nativeTestReply(request, recordingMonthCommand, result)
		binary.LittleEndian.PutUint16(reply[14:], variant)
		calendar.observe(reply)
		count++
		return len(packet), nil
	}
	for _, month := range []time.Month{time.February, time.March} {
		days, err := calendar.Days(ctx, time.Date(2026, month, 1, 0, 0, 0, 0, time.UTC))
		if err != nil || !slices.Equal(days, []int{int(month)}) {
			t.Fatalf("calendar month %s returned %v: %v", month, days, err)
		}
	}
	clips, err := calendar.Clips(ctx, clipDay)
	if err != nil || len(clips) != 1 || clips[0].Start != clipDay.Unix() || clips[0].End != clipDay.Unix()+30 {
		t.Fatalf("unexpected clip result %v: %v", clips, err)
	}
	if count != 3 || ctx.Err() != nil {
		t.Fatal("recording requests did not share the active session")
	}
}

func TestDailyCalendarWaitsForReplyWithoutRepeatingDeliveredRequest(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	ready := make(chan struct{})
	close(ready)
	key := []byte("0123456789abcdef")
	calendar := &recordingCalendar{
		ctx: ctx, startupDone: ready, ready: ready, key: key, sequence: 6, request: recordingMonthRequest,
	}
	day := time.Date(2026, time.April, 9, 0, 0, 0, 0, time.UTC)
	writes := 0
	calendar.write = func(packet []byte) (int, error) {
		writes++
		if writes == 1 {
			ack := encodeKCPSegment(MediaControlConversation, kcpACK, 0, 512, 0, 6, 7, nil)
			calendar.observeTransport(appendDatagramHMAC(ack, key))
			// Delay the actual clip list across two retransmission ticks.
			time.AfterFunc(600*time.Millisecond, func() {
				reply := nativeTestReply(recordingMonthRequest, recordingMonthCommand, recordingClipFixture(day))
				binary.LittleEndian.PutUint16(reply[14:], recordingClipVariant)
				calendar.observe(reply)
			})
		}
		return len(packet), nil
	}
	clips, err := calendar.Clips(ctx, day)
	if err != nil || len(clips) != 1 || clips[0].Start != day.Unix() || writes != 1 || calendar.sequence != 7 {
		t.Fatalf("calendar did not wait for the clip list after delivery: clips=%d, writes=%d, err=%v", len(clips), writes, err)
	}
}

func recordingClipFixture(day time.Time) []byte {
	payload := make([]byte, 40)
	fields := []uint32{0, uint32(day.Year()), uint32(day.Month()), uint32(day.Day()), 1, 7, uint32(day.Unix()), uint32(day.Unix()) + 30}
	for i, value := range fields {
		binary.LittleEndian.PutUint32(payload[i*4:], value)
	}
	return payload
}

func TestRecordingClipsRejectInvalidDateCountAndTime(t *testing.T) {
	day := time.Date(2026, time.April, 9, 0, 0, 0, 0, time.UTC)
	empty := recordingClipFixture(day)[:28]
	clear(empty[16:])
	clips, err := recordingClips(day, empty)
	if err != nil || clips == nil || len(clips) != 0 {
		t.Fatalf("empty day returned %v: %v", clips, err)
	}
	for offset, value := range map[int]uint32{12: 10, 16: 0xffffffff, 28: uint32(day.Unix()) - 1} {
		payload := recordingClipFixture(day)
		binary.LittleEndian.PutUint32(payload[offset:], value)
		if _, err := recordingClips(day, payload); err == nil {
			t.Fatalf("accepted malformed reply at offset %d", offset)
		}
	}
}

func TestRecordingClipsAcceptsDayLargerThanOneKilobyte(t *testing.T) {
	day := time.Date(2026, time.April, 9, 0, 0, 0, 0, time.UTC)
	entry := recordingClipFixture(day)
	const count = 85
	payload := make([]byte, 28+count*12)
	copy(payload, entry[:20])
	binary.LittleEndian.PutUint32(payload[16:], count)
	for i := 0; i < count; i++ {
		copy(payload[20+i*12:], entry[20:32])
	}
	clips, err := recordingClips(day, payload)
	if err != nil || len(clips) != count {
		t.Fatalf("camera returned %d parsed clips: %v", len(clips), err)
	}
}

func TestCalendarCanContinueAfterMissingReplyWithTransportReceipt(t *testing.T) {
	for _, confirmed := range []bool{true, false} {
		name := "without transport receipt"
		if confirmed {
			name = "with transport receipt"
		}
		t.Run(name, func(t *testing.T) {
			ready := make(chan struct{})
			close(ready)
			key := []byte("0123456789abcdef")
			calendar := &recordingCalendar{
				ctx: context.Background(), startupDone: ready, ready: ready, key: key,
				sequence: 6, request: recordingMonthRequest,
			}
			month := time.Date(2026, time.April, 1, 0, 0, 0, 0, time.UTC)
			request, cancel := context.WithCancel(context.Background())
			defer cancel()
			calendar.write = func(packet []byte) (int, error) {
				// Exercise the actual receive parser. Invalid tags must not
				// allow advancing the native send sequence.
				ack := appendDatagramHMAC(encodeKCPSegment(MediaControlConversation, kcpACK, 0, 512, 0, 6, 7, nil), key)
				if !confirmed {
					ack[len(ack)-1] ^= 1
				}
				calendar.observeTransport(ack)
				cancel()
				return len(packet), nil
			}
			if _, err := calendar.Days(request, month); err != context.Canceled {
				t.Fatalf("missing camera reply should fail the query: %v", err)
			}
			if !confirmed {
				if !calendar.blocked || calendar.sequence != 6 {
					t.Fatal("unconfirmed request changed the outgoing sequence")
				}
				calendar.observeTransport(appendDatagramHMAC(encodeKCPSegment(
					MediaControlConversation, kcpACK, 0, 512, 0, 6, 7, nil), key))
			}
			if calendar.blocked || calendar.sequence != 7 {
				t.Fatal("confirmed delivery did not advance the outgoing sequence")
			}
			calendar.write = func(packet []byte) (int, error) {
				reply := make([]byte, 20)
				binary.LittleEndian.PutUint32(reply[12:], 2)
				// A late reply to the abandoned request must not satisfy
				// the second request.
				calendar.observe(nativeTestReply(recordingMonthRequest, recordingMonthCommand, make([]byte, 20)))
				calendar.observe(nativeTestReply(recordingMonthRequest+1, recordingMonthCommand, reply))
				return len(packet), nil
			}
			days, err := calendar.Days(context.Background(), month)
			if err != nil || !slices.Equal(days, []int{1}) {
				t.Fatalf("next valid request returned %v: %v", days, err)
			}
		})
	}
}
