package lanmedia

import (
	"encoding/binary"
	"errors"
	"time"
)

const recordingClipVariant uint16 = 1

type RecordingClip struct {
	Start int64 `json:"start"`
	End   int64 `json:"end"`
}

func recordingClips(day time.Time, payload []byte) ([]RecordingClip, error) {
	const header, entry, trailer = 20, 12, 8
	if len(payload) < header+trailer || len(payload) > 1024 {
		return nil, errors.New("unrecognized camera clip reply size")
	}
	word := func(offset int) uint32 { return binary.LittleEndian.Uint32(payload[offset:]) }
	wireCount := word(16)
	if wireCount > (1024-header-trailer)/entry {
		return nil, errors.New("camera clip count exceeds reply capacity")
	}
	count := int(wireCount)
	if word(0) != 0 || word(4) != uint32(day.Year()) ||
		word(8) != uint32(day.Month()) || word(12) != uint32(day.Day()) ||
		len(payload) != header+count*entry+trailer {
		return nil, errors.New("camera clip reply does not match the requested day")
	}
	// Camera dates are local, but the bridge may be on a different time zone.
	// Leave room for the zone offset and for clips that cross midnight.
	midnight := time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, time.UTC)
	earliest, latest := midnight.Add(-24*time.Hour).Unix(), midnight.Add(48*time.Hour).Unix()
	clips := make([]RecordingClip, 0, count)
	for i := 0; i < count; i++ {
		offset := header + i*entry
		clip := RecordingClip{Start: int64(word(offset + 4)), End: int64(word(offset + 8))}
		if clip.Start < earliest || clip.End < clip.Start || clip.End >= latest {
			return nil, errors.New("camera returned an invalid clip time")
		}
		clips = append(clips, clip)
	}
	return clips, nil
}
