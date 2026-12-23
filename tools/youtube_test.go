package tools

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestParseYouTubeID(t *testing.T) {
	cases := []struct {
		name string
		url  string
		want string
		ok   bool
	}{
		{"watch", "https://www.youtube.com/watch?v=dQw4w9WgXcQ", "dQw4w9WgXcQ", true},
		{"watch extra params", "https://www.youtube.com/watch?v=abc123&list=PLxyz&t=10", "abc123", true},
		{"youtu.be", "https://youtu.be/dQw4w9WgXcQ", "dQw4w9WgXcQ", true},
		{"shorts", "https://www.youtube.com/shorts/abc123", "abc123", true},
		{"live", "https://www.youtube.com/live/abc123", "abc123", true},
		{"embed", "https://www.youtube.com/embed/abc123", "abc123", true},
		{"mobile", "https://m.youtube.com/watch?v=abc123", "abc123", true},
		{"music", "https://music.youtube.com/watch?v=abc123", "abc123", true},
		{"bare host", "https://youtube.com/watch?v=abc123", "abc123", true},
		{"non-youtube", "https://example.com/article", "", false},
		{"channel", "https://www.youtube.com/@somechannel", "", false},
		{"playlist", "https://www.youtube.com/playlist?list=PLxyz", "", false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := parseYouTubeID(tc.url)
			if ok != tc.ok || got != tc.want {
				t.Errorf("parseYouTubeID(%q) = (%q, %v), want (%q, %v)", tc.url, got, ok, tc.want, tc.ok)
			}
		})
	}
}

func TestFormatDuration(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"213", "3:33"},
		{"60", "1:00"},
		{"59", "0:59"},
		{"3600", "1:00:00"},
		{"3661", "1:01:01"},
		{"", ""},
		{"abc", ""},
	}
	for _, tc := range cases {
		if got := formatDuration(tc.in); got != tc.want {
			t.Errorf("formatDuration(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestFormatDate(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"2009-10-24T23:57:33-07:00", "2009-10-24"},
		{"2024-01-02", "2024-01-02"},
		{"short", "short"},
		{"", ""},
	}
	for _, tc := range cases {
		if got := formatDate(tc.in); got != tc.want {
			t.Errorf("formatDate(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestResolveSourceLanguage(t *testing.T) {
	trackList := captionTrackList{
		AudioTracks:            []audioTrack{{AudioTrackID: "ar.1"}, {AudioTrackID: "en-US.4"}},
		DefaultAudioTrackIndex: 1,
	}
	if got := resolveSourceLanguage(trackList, "ru"); got != "en-US" {
		t.Errorf("resolveSourceLanguage(audio metadata) = %q, want en-US", got)
	}

	if got := resolveSourceLanguage(captionTrackList{}, "ru"); got != "ru" {
		t.Errorf("resolveSourceLanguage(declared language) = %q, want ru", got)
	}

	if got := resolveSourceLanguage(captionTrackList{
		CaptionTracks:          []captionTrack{{LanguageCode: "en", Kind: "asr"}},
		AudioTracks:            []audioTrack{{CaptionTrackIndices: []int{0}}},
		DefaultAudioTrackIndex: 0,
	}, ""); got != "en" {
		t.Errorf("resolveSourceLanguage(caption index) = %q, want en", got)
	}

	original := captionTrack{LanguageCode: "ru", Kind: "asr"}
	original.Name.Runs = append(original.Name.Runs, struct {
		Text string `json:"text"`
	}{Text: "Russian (Original)"})
	if got := resolveSourceLanguage(captionTrackList{CaptionTracks: []captionTrack{original}}, ""); got != "ru" {
		t.Errorf("resolveSourceLanguage(original caption) = %q, want ru", got)
	}

	if got := resolveSourceLanguage(captionTrackList{}, ""); got != "" {
		t.Errorf("resolveSourceLanguage(no evidence) = %q, want empty", got)
	}
}

func TestSelectTrackForLanguage(t *testing.T) {
	englishASR := captionTrack{LanguageCode: "en", Kind: "asr"}
	englishManual := captionTrack{LanguageCode: "en", Kind: ""}
	arabicASR := captionTrack{LanguageCode: "ar", Kind: "asr"}
	russianASR := captionTrack{LanguageCode: "ru", Kind: "asr"}

	tracks := []captionTrack{arabicASR, englishASR, englishManual, russianASR}
	got := selectTrackForLanguage(tracks, "en-US")
	if got == nil || got.LanguageCode != "en" || got.Kind != "" {
		t.Errorf("selectTrackForLanguage(en-US) = %+v, want manual English", got)
	}

	got = selectTrackForLanguage(tracks, "ru")
	if got == nil || got.LanguageCode != "ru" || got.Kind != "asr" {
		t.Errorf("selectTrackForLanguage(ru) = %+v, want Russian ASR", got)
	}

	if got := selectTrackForLanguage(tracks, "de"); got != nil {
		t.Errorf("selectTrackForLanguage(de) = %+v, want nil", got)
	}
}

func TestSelectTrackForLanguageRejectsTranslatedTrack(t *testing.T) {
	translated := captionTrack{LanguageCode: "en", Kind: "asr", BaseURL: "https://example.com/timedtext?lang=ar&tlang=en"}
	if got := selectTrackForLanguage([]captionTrack{translated}, "en"); got != nil {
		t.Errorf("selectTrackForLanguage() = %+v, want nil for translated track", got)
	}
}

func TestDecodePlayerLanguageMetadata(t *testing.T) {
	var player innertubePlayerResponse
	data := []byte(`{"videoDetails":{"language":"ru"},"captions":{"playerCaptionsTracklistRenderer":{"defaultAudioTrackIndex":1,"audioTracks":[{"audioTrackId":"ar.1"},{"audioTrackId":"en-US.4","captionTrackIndices":[0]}]}}}`)
	if err := json.Unmarshal(data, &player); err != nil {
		t.Fatal(err)
	}
	tracks := player.Captions.PlayerCaptionsTracklistRenderer
	if tracks.DefaultAudioTrackIndex != 1 || tracks.AudioTracks[1].AudioTrackID != "en-US.4" || tracks.AudioTracks[1].CaptionTrackIndices[0] != 0 || player.VideoDetails.Language != "ru" {
		t.Errorf("decoded player metadata = %+v, want audio and declared languages", player)
	}
}

func TestRenderTranscript(t *testing.T) {
	cues := []transcriptCue{
		{Text: "hello", Start: 0, Duration: 1},
		{Text: "world", Start: 1, Duration: 1},
		{Text: "sponsor", Start: 5, Duration: 2},
		{Text: "sponsor2", Start: 6, Duration: 2},
		{Text: "goodbye", Start: 10, Duration: 1},
	}

	segments := []skipSegment{
		{Segment: []float64{5, 8}, Category: "sponsor"},
	}

	got := renderTranscript(cues, segments)
	want := "hello world\n[removed: sponsor]\ngoodbye"
	if got != want {
		t.Errorf("renderTranscript =\n%q\nwant\n%q", got, want)
	}
}

func TestRenderTranscriptNoSegments(t *testing.T) {
	cues := []transcriptCue{
		{Text: "a", Start: 0, Duration: 1},
		{Text: "b", Start: 1, Duration: 1},
	}
	got := renderTranscript(cues, nil)
	if got != "a b" {
		t.Errorf("renderTranscript = %q, want %q", got, "a b")
	}
}

func TestOverlappingSegmentIndex(t *testing.T) {
	segments := []skipSegment{
		{Segment: []float64{5, 8}, Category: "sponsor"},
	}

	cases := []struct {
		cue  transcriptCue
		want int
	}{
		{transcriptCue{Start: 0, Duration: 1}, -1},
		{transcriptCue{Start: 5, Duration: 1}, 0},
		{transcriptCue{Start: 7, Duration: 2}, 0},
		{transcriptCue{Start: 4.5, Duration: 1}, 0}, // overlaps at boundary
		{transcriptCue{Start: 8, Duration: 1}, -1},  // starts right at end
	}
	for _, tc := range cases {
		if got := overlappingSegmentIndex(tc.cue, segments); got != tc.want {
			t.Errorf("overlappingSegmentIndex(%+v) = %d, want %d", tc.cue, got, tc.want)
		}
	}
}

func TestParseTranscriptCleanup(t *testing.T) {
	// Representative duplicate display cues from 0e3GPea1Tyg's manual track.
	xmlData := `<transcript>
<text start="0.133" dur="1.801">&#8203;&lt;font color="#00BCE7"&gt;&lt;b&gt;- [Mr. Beast] I&amp;#39;ve
recreated every single set&lt;/b&gt;&lt;/font&gt;&#8203;</text>
<text start="0.133" dur="1.801">&#8203;&lt;font color="#00BCE7"&gt;&lt;b&gt;- [Mr. Beast] I&amp;#39;ve
recreated every single set&lt;/b&gt;&lt;/font&gt;&#8203;</text>
</transcript>`
	got, err := parseTranscriptXML(xmlData)
	if err != nil {
		t.Fatal(err)
	}
	want := []transcriptCue{{Text: "- [Mr. Beast] I've recreated every single set", Start: 0.133, Duration: 1.801}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("cues = %+v, want %+v", got, want)
	}
}

func TestParseTranscriptCleanupPreservesSpeech(t *testing.T) {
	cases := []struct {
		name string
		xml  string
		want []transcriptCue
	}{
		{"separated duplicates and repetition", `<text start="0" dur="1">&lt;b&gt;Hello&lt;/b&gt;</text><text start="0" dur="1">other</text><text start="0" dur="1">Hello</text><text start="1" dur="1">Hello</text><text start="1" dur="2">Hello</text>`, []transcriptCue{
			{Text: "Hello", Start: 0, Duration: 1},
			{Text: "other", Start: 0, Duration: 1},
			{Text: "Hello", Start: 1, Duration: 1},
			{Text: "Hello", Start: 1, Duration: 2},
		}},
		{"presentation only", `<text start="0" dur="1">&lt;font&gt;&lt;b&gt; &#8203; &lt;/b&gt;&lt;/font&gt;</text>`, []transcriptCue{}},
		{"styling and whitespace", `<text start="0" dur="1">&lt;SPAN&gt;&lt;i&gt;Hello&lt;/i&gt;&lt;BR/&gt;&lt;u&gt; world &lt;/u&gt;&lt;/SPAN&gt;
&amp;nbsp; again</text>`, []transcriptCue{{Text: "Hello world again", Duration: 1}}},
		{"literal text and unicode", `<text start="0" dur="1">2 &lt; 3 &amp;lt;b&amp;gt;literal&amp;lt;/b&amp;gt; &lt;unknown&gt; می&#8204;روم 👩&#8205;💻 &amp;amp;lt;</text>`, []transcriptCue{{Text: "2 < 3 <b>literal</b> <unknown> می\u200cروم 👩\u200d💻 &lt;", Duration: 1}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := parseTranscriptXML("<transcript>" + tc.xml + "</transcript>")
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("cues = %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestCleanTranscriptSponsorBlock(t *testing.T) {
	xmlData := `<transcript>
<text start="0" dur="1">&lt;b&gt;hello&lt;/b&gt;</text>
<text start="0" dur="1">hello</text>
<text start="5" dur="2">&lt;font&gt;buy now&lt;/font&gt;</text>
<text start="5" dur="2">buy now</text>
<text start="8" dur="1">hello</text>
</transcript>`
	cues, err := parseTranscriptXML(xmlData)
	if err != nil {
		t.Fatal(err)
	}
	segments := []skipSegment{{Segment: []float64{5, 7}, Category: "sponsor"}}
	if got, want := renderTranscript(cues, segments), "hello\n[removed: sponsor]\nhello"; got != want {
		t.Errorf("renderTranscript = %q, want %q", got, want)
	}
}

func TestParseTranscriptXML(t *testing.T) {
	xmlData := `<transcript><text start="0" dur="1">Hello &amp; hi</text><text start="1" dur="1">world</text></transcript>`
	cues, err := parseTranscriptXML(xmlData)
	if err != nil {
		t.Fatal(err)
	}
	if len(cues) != 2 {
		t.Fatalf("got %d cues, want 2", len(cues))
	}
	if cues[0].Text != "Hello & hi" {
		t.Errorf("cues[0].Text = %q, want %q", cues[0].Text, "Hello & hi")
	}
	if cues[1].Start != 1 || cues[1].Duration != 1 {
		t.Errorf("cues[1] = %+v", cues[1])
	}
}
