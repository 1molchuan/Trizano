package notify

import (
	"math"

	"github.com/egoist/mygo/audio"
)

const (
	// toneSeconds is how long one beep of the web's WebAudio tones lasts.
	toneSeconds = 0.12
	// loudness is the gain a beep starts at, which falls to quiet by its
	// end, as the web's does.
	loudness, quiet = 0.12, 0.001
	// sampleRate is the rate the tones are made at, the audio output's own
	// so that nothing resamples them.
	sampleRate = 48000
)

// tones are the pitches of each kind's beeps in hertz, a beep each
// toneSeconds, 0 being a pause: finished work rises 880 to 1320 Hz; a
// question or a failure knocks twice at 660 Hz.
var tones = map[Kind][]float64{Completed: {880, 1320}, Input: {660, 0, 660}, Failed: {660, 0, 660}}

var sounds = map[Kind]*audio.Sound{}

// synthesize makes the samples of a kind's beeps: sines whose gain falls
// exponentially from loudness to quiet over each beep, as the web's gain
// node ramps.
func synthesize(kind Kind) []float32 {
	each := int(toneSeconds * sampleRate)
	out := make([]float32, each*len(tones[kind]))
	for i, hz := range tones[kind] {
		if hz == 0 {
			continue
		}
		for j := range each {
			t := float64(j) / sampleRate
			gain := loudness * math.Pow(quiet/loudness, t/toneSeconds)
			out[i*each+j] = float32(gain * math.Sin(2*math.Pi*hz*t))
		}
	}
	return out
}

// playSound beeps for a kind, over any beep still sounding. The audio
// output starts on the first play, and in a browser on the first input.
func playSound(kind Kind) {
	snd, ok := sounds[kind]
	if !ok {
		snd = audio.NewSound(sampleRate, 1, synthesize(kind))
		sounds[kind] = snd
	}
	snd.Play()
}
