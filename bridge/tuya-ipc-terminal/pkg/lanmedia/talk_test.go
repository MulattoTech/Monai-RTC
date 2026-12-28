// [AI-CONTRIBUTION] Agent: Codex; Model: GPT-6; Date: 2026-10-07
// Objective: Pin the APK-derived camera speaker framing independently of UI.
package lanmedia

import (
	"bytes"
	"context"
	"encoding/binary"
	"testing"
)

func TestSpeakerProbeAlwaysSendsStopAndNeverAudio(t *testing.T) {
	for _, startStatus := range []uint16{0, 4} {
		probe := newSpeakerProbe()
		startup := make(chan struct{})
		close(startup)
		ready := make([]byte, 44)
		for i, word := range []uint32{mediaStartMagic, mediaAudioInfoRequest, 1, 2, 24, 0, 1, 129, 3, 1, 0} {
			binary.LittleEndian.PutUint32(ready[i*4:], word)
		}
		probe.observe(ready)
		key := []byte("0123456789abcdef")
		var requests []uint32
		respond := func(id uint32, command, result uint16) {
			packet := make([]byte, 20)
			binary.LittleEndian.PutUint32(packet, mediaStartMagic)
			binary.LittleEndian.PutUint32(packet[4:], id)
			binary.LittleEndian.PutUint32(packet[8:], 1)
			binary.LittleEndian.PutUint16(packet[12:], command)
			binary.LittleEndian.PutUint16(packet[14:], result)
			probe.observe(packet)
		}
		write := func(packet []byte) (int, error) {
			kcp, err := verifyAndStripDatagramHMAC(packet, key)
			if err != nil {
				t.Fatal(err)
			}
			if binary.LittleEndian.Uint32(kcp) != MediaControlConversation {
				t.Fatal("speaker probe wrote a packet outside the control conversation")
			}
			body, err := decryptSegmentCBC(kcp[kcpHeaderLength:], key)
			if err != nil {
				t.Fatal(err)
			}
			if len(body) != 28 || binary.LittleEndian.Uint16(body[12:]) != speakerCommand {
				t.Fatalf("unexpected speaker request body length %d", len(body))
			}
			id := binary.LittleEndian.Uint32(body[4:])
			op := binary.LittleEndian.Uint32(body[24:])
			if op != uint32(len(requests)) || binary.LittleEndian.Uint32(kcp[12:]) != 6+op {
				t.Fatal("speaker start and stop were not sent in sequence")
			}
			requests = append(requests, id)
			if op == 0 {
				respond(id, 2, 0)
				respond(id+20, speakerCommand, 0)
				respond(id, speakerCommand, startStatus)
			} else {
				respond(id, speakerCommand, 0)
			}
			return len(packet), nil
		}
		err := probe.run(context.Background(), startup, write, key, 6)
		if (err == nil) != (startStatus == 0) {
			t.Fatalf("unexpected result for start status %d: %v", startStatus, err)
		}
		if len(requests) != 2 || requests[0] != speakerStartRequest || requests[1] != speakerStopRequest {
			t.Fatalf("probe did not close speaker after start: %v", requests)
		}
	}
}

func TestNativeSpeakerControlFraming(t *testing.T) {
	for _, operation := range []uint32{0, 1} {
		testNativeSpeakerControl(t, operation)
	}
}

func testNativeSpeakerControl(t *testing.T, operation uint32) {
	t.Helper()
	key := []byte("0123456789abcdef")
	wire, err := buildNativeControl(6, 0x10007, 8, []uint32{0, operation}, key)
	if err != nil {
		t.Fatal(err)
	}
	packet, err := verifyAndStripDatagramHMAC(wire, key)
	if err != nil {
		t.Fatal(err)
	}
	if binary.LittleEndian.Uint32(packet[:4]) != 0 || binary.LittleEndian.Uint32(packet[12:16]) != 6 {
		t.Fatal("wrong conversation/sequence")
	}
	plain, err := decryptSegmentCBC(packet[24:], key)
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range []uint32{0x12345678, 0x10007, 0, 8, 8, 0, operation} {
		if binary.LittleEndian.Uint32(plain[i*4:]) != want {
			t.Fatalf("field %d", i)
		}
	}
}

func TestTalkPacketIsProprietaryPCMNotRTP(t *testing.T) {
	pcm := []byte{1, 2, 3, 4}
	p := buildTalkPCM(7, [4]uint32{129, 3, 1, 0}, 1234, pcm)
	for i, want := range []uint32{0x12345678, 7, 129, 3, 1, 0, 1234, 4} {
		if binary.LittleEndian.Uint32(p[i*4:]) != want {
			t.Fatalf("field %d", i)
		}
	}
	if !bytes.Equal(p[32:], pcm) {
		t.Fatal("PCM changed")
	}
}
func TestLiveSpeakerCheckCleansUpOnClientCancellationAndLostReplies(t *testing.T) {
	for _, tc := range []struct {
		name       string
		loseStart  bool
		rejectStop bool
	}{
		{name: "client canceled after START"},
		{name: "transport confirmed START but reply lost", loseStart: true},
		{name: "STOP rejected", rejectStop: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			session, disconnect := context.WithCancelCause(context.Background())
			defer disconnect(nil)
			client, cancel := context.WithCancel(context.Background())
			defer cancel()
			ready := make(chan struct{})
			close(ready)
			key := []byte("0123456789abcdef")
			control := &recordingCalendar{
				ctx: session, startupDone: ready, ready: ready, key: key,
				sequence: 7, request: recordingMonthRequest + 1, disconnect: disconnect,
			}
			writes := 0
			control.write = func(packet []byte) (int, error) {
				kcp, err := verifyAndStripDatagramHMAC(packet, key)
				if err != nil {
					t.Fatal(err)
				}
				body, err := decryptSegmentCBC(kcp[kcpHeaderLength:], key)
				if err != nil {
					t.Fatal(err)
				}
				sequence := binary.LittleEndian.Uint32(kcp[12:])
				id := binary.LittleEndian.Uint32(body[4:])
				if binary.LittleEndian.Uint32(kcp) != MediaControlConversation ||
					len(body) != 28 || binary.LittleEndian.Uint16(body[12:]) != speakerCommand ||
					sequence != uint32(7+writes) || id != recordingMonthRequest+1+uint32(writes) ||
					binary.LittleEndian.Uint32(body[24:]) != uint32(writes) {
					t.Fatal("speaker check sent an unexpected packet or replay")
				}
				writes++
				reply := nativeTestReply(id, speakerCommand, nil)
				if writes == 1 {
					cancel()
					control.observe(nativeTestReply(id, recordingMonthCommand, nil))
					if tc.loseStart {
						ack := encodeKCPSegment(MediaControlConversation, kcpACK, 0, 512, 0, sequence, sequence+1, nil)
						control.observeTransport(appendDatagramHMAC(ack, key))
						return len(packet), nil
					}
				} else if tc.rejectStop {
					binary.LittleEndian.PutUint16(reply[14:], 4)
				}
				control.observe(reply)
				return len(packet), nil
			}
			err := control.CheckSpeaker(client)
			if (err != nil) != (tc.loseStart || tc.rejectStop) || writes != 2 {
				t.Fatalf("speaker result=%v writes=%d", err, writes)
			}
			if (context.Cause(session) != nil) != tc.rejectStop {
				t.Fatalf("unexpected media session result: %v", context.Cause(session))
			}
		})
	}
}
