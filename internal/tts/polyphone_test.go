package tts

import "testing"

func TestCorrectLineReplacesPolyphones(t *testing.T) {
	cases := []struct {
		text   string
		pinyin string
		want   string
	}{
		{"远上寒山石径斜", "yuǎn shàng hán shān shí jìng xié", "远上寒山石径邪"},
		{"乡音无改鬓毛衰", "xiāng yīn wú gǎi bìn máo cuī", "乡音无改鬓毛催"},
		{"高处不胜寒", "gāo chù bù shēng hán", "高处不升寒"},
		{"一骑红尘妃子笑", "yī jì hóng chén fēi zǐ xiào", "一记红尘妃子笑"},
		{"风吹草低见牛羊", "fēng chuī cǎo dī xiàn niú yáng", "风吹草低现牛羊"},
		// Listed readings are rewritten even when everyday (见 jiàn), so the
		// engines never guess; the homophone reads exactly the same.
		{"相见时难别亦难", "xiāng jiàn shí nán bié yì nán", "香建时难别亦难"},
		// Mismatched counts are left untouched.
		{"床前明月光", "chuáng qián", "床前明月光"},
	}
	for _, c := range cases {
		got, changed := CorrectLine(c.text, c.pinyin)
		if got != c.want {
			t.Errorf("CorrectLine(%q) = %q, want %q", c.text, got, c.want)
		}
		if wantChanged := got != c.text; changed != wantChanged {
			t.Errorf("CorrectLine(%q) changed = %v, want %v", c.text, changed, wantChanged)
		}
	}
}

func TestCorrectLineKeepsPunctuationAligned(t *testing.T) {
	// Punctuation takes no syllable but keeps its place.
	got, _ := CorrectLine("远上寒山石径斜，白云生处有人家。", "yuǎn shàng hán shān shí jìng xié bái yún shēng chù yǒu rén jiā")
	if want := "远上寒山石径邪，白云生处有人家。"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestCorrectLineEverydayReadingsToo(t *testing.T) {
	// Everyday readings are rewritten as well: the engines misread 朝 as
	// cháo where a poem says zhāo.
	cases := []struct {
		text   string
		pinyin string
		want   string
	}{
		{"朝如青丝暮成雪", "zhāo rú qīng sī mù chéng xuě", "昭如青丝暮成雪"},
		{"高堂明镜悲白发", "gāo táng míng jìng bēi bái fà", "高堂明镜悲白法"},
		{"且为乐", "qiě wéi lè", "且为勒"},
		{"斗酒十千", "dǒu jiǔ shí qiān", "抖酒十千"},
		{"江月何年初照人", "jiāng yuè hé nián chū zhào rén", "江月何年初照人"},
	}
	for _, c := range cases {
		got, changed := CorrectLine(c.text, c.pinyin)
		if got != c.want {
			t.Errorf("CorrectLine(%q) = %q, want %q", c.text, got, c.want)
		}
		if wantChanged := got != c.text; changed != wantChanged {
			t.Errorf("CorrectLine(%q) changed = %v, want %v", c.text, changed, wantChanged)
		}
	}
}

func TestCorrectCharsByReadings(t *testing.T) {
	readings := map[string]string{"朝": "zhāo", "发": "fà"}
	got, changed := CorrectChars("朝如青丝暮成雪，高堂明镜悲白发。", readings)
	if !changed {
		t.Fatal("correction reported no change")
	}
	if want := "昭如青丝暮成雪，高堂明镜悲白法。"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}

	// Unknown characters and unknown readings change nothing.
	same, changed := CorrectChars("朝如青丝", map[string]string{"朝": "bogus", "如": "rú"})
	if changed || same != "朝如青丝" {
		t.Fatalf("unknown readings rewrote the text: %q", same)
	}
	same, changed = CorrectChars("朝如青丝", nil)
	if changed || same != "朝如青丝" {
		t.Fatalf("empty readings rewrote the text: %q", same)
	}
}
