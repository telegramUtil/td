package tg

import (
	"bytes"
	"encoding/binary"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/gotd/td/bin"
	"github.com/gotd/td/tmap"
)

// putFlagsWithBits 将原结构体编码出的 Bare 字节流的指定 32-bit flag 槽位按位或上 extraBits。
func patchFlagsWord(bare []byte, wordOffset int, extraBits uint32) []byte {
	out := append([]byte(nil), bare...)
	off := wordOffset * bin.Word
	v := binary.LittleEndian.Uint32(out[off : off+bin.Word])
	binary.LittleEndian.PutUint32(out[off:off+bin.Word], v|extraBits)
	return out
}

// encodeMessageLayer239Raw 严格按照 Layer 239 api.tl:126 布局编码 message#f901a47e。
// 当 mediaRaw 非空时，将直接写入该原始 MessageMedia 字节（便于在消息内嵌套 Layer 239 documentAttributeVideo）。
func encodeMessageLayer239Raw(
	t *testing.T,
	m *Message,
	transcribed bool,
	timestamps [][2]int,
	mediaRaw []byte,
) []byte {
	t.Helper()

	cp := *m
	if mediaRaw != nil {
		// 确保 flags.9 被置位
		cp.Flags.Set(9)
		cp.Media = nil
	}
	cp.SetFlags()
	flags := cp.Flags
	flags2 := cp.Flags2
	if mediaRaw != nil {
		flags.Set(9)
	}
	if transcribed {
		flags2.Set(14)
	}
	if timestamps != nil {
		flags2.Set(15)
	}

	var b bin.Buffer
	b.PutID(MessageLayer239TypeID)
	require.NoError(t, flags.Encode(&b))
	require.NoError(t, flags2.Encode(&b))
	b.PutInt(cp.ID)
	if flags.Has(8) {
		require.NoError(t, cp.FromID.Encode(&b))
	}
	if flags.Has(29) {
		b.PutInt(cp.FromBoostsApplied)
	}
	if flags2.Has(12) {
		b.PutString(cp.FromRank)
	}
	require.NoError(t, cp.PeerID.Encode(&b))
	if flags.Has(28) {
		require.NoError(t, cp.SavedPeerID.Encode(&b))
	}
	if flags.Has(2) {
		require.NoError(t, cp.FwdFrom.Encode(&b))
	}
	if flags.Has(11) {
		b.PutLong(cp.ViaBotID)
	}
	if flags2.Has(0) {
		b.PutLong(cp.ViaBusinessBotID)
	}
	if flags2.Has(19) {
		require.NoError(t, cp.GuestchatViaFrom.Encode(&b))
	}
	if flags.Has(3) {
		require.NoError(t, cp.ReplyTo.Encode(&b))
	}
	b.PutInt(cp.Date)
	b.PutString(cp.Message)

	// Layer 239 新增字段：位于 message:string 与 media 之间。
	if flags2.Has(15) {
		b.PutVectorHeader(len(timestamps))
		for _, ts := range timestamps {
			b.PutID(transcriptionTimestampTypeID)
			b.PutInt(ts[0])
			b.PutInt(ts[1])
		}
	}

	if flags.Has(9) {
		if mediaRaw != nil {
			b.Put(mediaRaw)
		} else {
			require.NoError(t, cp.Media.Encode(&b))
		}
	}
	if flags.Has(6) {
		require.NoError(t, cp.ReplyMarkup.Encode(&b))
	}
	if flags.Has(7) {
		b.PutVectorHeader(len(cp.Entities))
		for _, e := range cp.Entities {
			require.NoError(t, e.Encode(&b))
		}
	}
	if flags.Has(10) {
		b.PutInt(cp.Views)
		b.PutInt(cp.Forwards)
	}
	if flags.Has(23) {
		require.NoError(t, cp.Replies.Encode(&b))
	}
	if flags.Has(15) {
		b.PutInt(cp.EditDate)
	}
	if flags.Has(16) {
		b.PutString(cp.PostAuthor)
	}
	if flags.Has(17) {
		b.PutLong(cp.GroupedID)
	}
	if flags.Has(20) {
		require.NoError(t, cp.Reactions.Encode(&b))
	}
	if flags.Has(22) {
		b.PutVectorHeader(len(cp.RestrictionReason))
		for _, r := range cp.RestrictionReason {
			require.NoError(t, r.Encode(&b))
		}
	}
	if flags.Has(25) {
		b.PutInt(cp.TTLPeriod)
	}
	if flags.Has(30) {
		b.PutInt(cp.QuickReplyShortcutID)
	}
	if flags2.Has(2) {
		b.PutLong(cp.Effect)
	}
	if flags2.Has(3) {
		require.NoError(t, cp.Factcheck.Encode(&b))
	}
	if flags2.Has(5) {
		b.PutInt(cp.ReportDeliveryUntilDate)
	}
	if flags2.Has(6) {
		b.PutLong(cp.PaidMessageStars)
	}
	if flags2.Has(7) {
		require.NoError(t, cp.SuggestedPost.Encode(&b))
	}
	if flags2.Has(10) {
		b.PutInt(cp.ScheduleRepeatPeriod)
	}
	if flags2.Has(11) {
		b.PutString(cp.SummaryFromLanguage)
	}
	if flags2.Has(13) {
		require.NoError(t, cp.RichMessage.Encode(&b))
	}
	return b.Copy()
}

// encodeVideoDisplayMetadataAllEvents 构造包含全部 5 种 VideoMessageTrackEventData 及全部 4 种形状的完整元数据。
func encodeVideoDisplayMetadataAllEvents() []byte {
	var b bin.Buffer
	b.PutID(videoMessageDisplayMetadataTypeID)
	// 共 8 条事件：trackMap(单轨)、trackMap(双轨)、layout、shape×4、pipMove、pipCorner -> 9 条
	b.PutVectorHeader(9)

	// 1. trackMap（仅 primary，flags.0=0）
	b.PutID(videoMessageTrackEventTypeID)
	b.PutUint32(0) // flags: instant=false
	b.PutLong(100)
	b.PutID(videoMessageTrackEventDataTrackMapTypeID)
	b.PutUint32(0) // secondary unset
	b.PutID(videoMessageMappedTrackTypeID)
	b.PutID(rectTypeID)
	b.PutInt(0)
	b.PutInt(0)
	b.PutInt(320)
	b.PutInt(320)

	// 2. trackMap（primary + secondary，flags.0=1）
	b.PutID(videoMessageTrackEventTypeID)
	b.PutUint32(1 << 0) // instant=true
	b.PutLong(200)
	b.PutID(videoMessageTrackEventDataTrackMapTypeID)
	b.PutUint32(1 << 0) // secondary set
	b.PutID(videoMessageMappedTrackTypeID)
	b.PutID(rectTypeID)
	b.PutInt(10)
	b.PutInt(20)
	b.PutInt(400)
	b.PutInt(400)
	b.PutID(videoMessageMappedTrackTypeID)
	b.PutID(rectTypeID)
	b.PutInt(50)
	b.PutInt(60)
	b.PutInt(120)
	b.PutInt(120)

	// 3. layout（swapped=1, pip=1）
	b.PutID(videoMessageTrackEventTypeID)
	b.PutUint32(0)
	b.PutLong(300)
	b.PutID(videoMessageTrackEventDataLayoutTypeID)
	b.PutUint32((1 << 0) | (1 << 1))

	// 4–7. 全部 4 种 shape
	for i, shapeID := range []uint32{
		videoMessageShapeCircleTypeID,
		videoMessageShapeHeartTypeID,
		videoMessageShapeHexagonTypeID,
		videoMessageShapeSquircleTypeID,
	} {
		b.PutID(videoMessageTrackEventTypeID)
		b.PutUint32(0)
		b.PutLong(int64(400 + i*10))
		b.PutID(videoMessageTrackEventDataShapeTypeID)
		b.PutID(shapeID)
	}

	// 8. pipMove
	b.PutID(videoMessageTrackEventTypeID)
	b.PutUint32(1 << 0)
	b.PutLong(500)
	b.PutID(videoMessageTrackEventDataPipMoveTypeID)
	b.PutInt(128)
	b.PutInt(256)

	// 9. pipCorner（left=1, bottom=1）
	b.PutID(videoMessageTrackEventTypeID)
	b.PutUint32(0)
	b.PutLong(600)
	b.PutID(videoMessageTrackEventDataPipCornerTypeID)
	b.PutUint32((1 << 0) | (1 << 1))

	return b.Copy()
}

func encodeDocumentAttributeVideoLayer239(t *testing.T, v *DocumentAttributeVideo, withDisplayMetadata bool) []byte {
	t.Helper()
	var bare bin.Buffer
	require.NoError(t, v.EncodeBare(&bare))
	rawBare := bare.Copy()
	if withDisplayMetadata {
		rawBare = patchFlagsWord(rawBare, 0, 1<<6)
	}
	var out bin.Buffer
	out.PutID(DocumentAttributeVideoLayer239TypeID)
	out.Put(rawBare)
	if withDisplayMetadata {
		out.Put(encodeVideoDisplayMetadataAllEvents())
	}
	return out.Copy()
}

func encodeDocumentWithRawAttrs(t *testing.T, doc *Document, attrRaws ...[]byte) []byte {
	t.Helper()
	cp := *doc
	cp.SetFlags()
	var b bin.Buffer
	b.PutID(DocumentTypeID)
	require.NoError(t, cp.Flags.Encode(&b))
	b.PutLong(cp.ID)
	b.PutLong(cp.AccessHash)
	b.PutBytes(cp.FileReference)
	b.PutInt(cp.Date)
	b.PutString(cp.MimeType)
	b.PutLong(cp.Size)
	if cp.Flags.Has(0) {
		b.PutVectorHeader(len(cp.Thumbs))
		for _, th := range cp.Thumbs {
			require.NoError(t, th.Encode(&b))
		}
	}
	if cp.Flags.Has(1) {
		b.PutVectorHeader(len(cp.VideoThumbs))
		for _, vt := range cp.VideoThumbs {
			require.NoError(t, vt.Encode(&b))
		}
	}
	b.PutInt(cp.DCID)
	b.PutVectorHeader(len(attrRaws))
	for _, raw := range attrRaws {
		b.Put(raw)
	}
	return b.Copy()
}

func encodeMessageMediaDocumentWithRawDoc(docRaw []byte) []byte {
	var b bin.Buffer
	b.PutID(MessageMediaDocumentTypeID)
	// flags.0=document, flags.6=video
	b.PutUint32((1 << 0) | (1 << 6))
	b.Put(docRaw)
	return b.Copy()
}

func encodeWalletCardLayer239(t *testing.T, c *WalletCard, stakedBalance, monthlyProfit *int64) []byte {
	t.Helper()
	var bare bin.Buffer
	require.NoError(t, c.EncodeBare(&bare))
	rawBare := bare.Copy()
	var extra uint32
	if stakedBalance != nil {
		extra |= 1 << 2
	}
	if monthlyProfit != nil {
		extra |= 1 << 3
	}
	if extra != 0 {
		rawBare = patchFlagsWord(rawBare, 0, extra)
	}
	var out bin.Buffer
	out.PutID(WalletCardLayer239TypeID)
	out.Put(rawBare)
	if stakedBalance != nil {
		out.PutLong(*stakedBalance)
	}
	if monthlyProfit != nil {
		out.PutLong(*monthlyProfit)
	}
	return out.Copy()
}

func encodeStarGiftUniqueLayer239(t *testing.T, g *StarGiftUnique, weekAgoUSD *int64) []byte {
	t.Helper()
	var bare bin.Buffer
	require.NoError(t, g.EncodeBare(&bare))
	rawBare := bare.Copy()
	if weekAgoUSD != nil {
		rawBare = patchFlagsWord(rawBare, 0, 1<<22)
	}
	var out bin.Buffer
	out.PutID(StarGiftUniqueLayer239TypeID)
	out.Put(rawBare)
	if weekAgoUSD != nil {
		out.PutLong(*weekAgoUSD)
	}
	return out.Copy()
}

func encodeBotProfileWidget(canQuery, bgQuery bool, payload []byte, pubData *string, pubHash int64, chatData *string) []byte {
	var b bin.Buffer
	b.PutID(botProfileWidgetTypeID)
	var flags uint32
	if canQuery {
		flags |= 1 << 0
	}
	if bgQuery {
		flags |= 1 << 1
	}
	if pubData != nil {
		flags |= 1 << 2
	}
	if chatData != nil {
		flags |= 1 << 3
	}
	b.PutUint32(flags)
	b.PutBytes(payload)
	if pubData != nil {
		b.PutString(*pubData)
		b.PutLong(pubHash)
	}
	if chatData != nil {
		b.PutString(*chatData)
	}
	return b.Copy()
}

func sampleRichMessage() *Message {
	m := &Message{
		Out:                 true,
		Post:                true,
		ID:                  98765,
		FromID:              &PeerUser{UserID: 10001},
		FromBoostsApplied:   2,
		FromRank:            "admin",
		PeerID:              &PeerChannel{ChannelID: 20002},
		Date:                1767100000,
		Message:             "hello layer 239",
		Entities:            []MessageEntityClass{&MessageEntityBold{Offset: 0, Length: 5}},
		Views:               420,
		Forwards:            17,
		PostAuthor:          "editor",
		GroupedID:           778899,
		TTLPeriod:           86400,
		SummaryFromLanguage: "zh",
		Media:               &MessageMediaEmpty{},
	}
	m.SetFlags()
	return m
}

func sampleStarGiftUnique() *StarGiftUnique {
	g := &StarGiftUnique{
		RequirePremium:      true,
		ThemeAvailable:      true,
		ID:                  55501,
		GiftID:              66602,
		Title:               "Golden Star",
		Slug:                "GoldenStar-42",
		Num:                 42,
		OwnerID:             &PeerUser{UserID: 30003},
		OwnerName:           "alice",
		Attributes:          []StarGiftAttributeClass{&StarGiftAttributeBackdrop{Name: "Midnight", BackdropID: 7, CenterColor: 1, EdgeColor: 2, PatternColor: 3, TextColor: 4, Rarity: &StarGiftAttributeRarity{Permille: 50}}},
		AvailabilityIssued:  100,
		AvailabilityTotal:   1000,
		OfferMinStars:       500,
		CraftChancePermille: 250,
	}
	g.SetFlags()
	return g
}

func TestLayerRemains234AndL234RoundTrips(t *testing.T) {
	require.Equal(t, 234, Layer)

	t.Run("Message_L234", func(t *testing.T) {
		orig := sampleRichMessage()
		var buf bin.Buffer
		require.NoError(t, orig.Encode(&buf))

		id, err := buf.PeekID()
		require.NoError(t, err)
		require.Equal(t, uint32(MessageTypeID), id)

		// 同时验证我们自定义的 L239 编码器在关闭新 flag 时与 L234 EncodeBare 逐字节等价。
		rawL239NoFlags := encodeMessageLayer239Raw(t, orig, false, nil, nil)
		require.Equal(t, buf.Raw()[bin.Word:], rawL239NoFlags[bin.Word:])

		var got Message
		require.NoError(t, got.Decode(&buf))
		require.Zero(t, buf.Len())
		require.Equal(t, orig.ID, got.ID)
		require.Equal(t, orig.Message, got.Message)
		require.Equal(t, orig.Views, got.Views)
		require.Equal(t, orig.SummaryFromLanguage, got.SummaryFromLanguage)
	})

	t.Run("DocumentAttributeVideo_L234", func(t *testing.T) {
		orig := &DocumentAttributeVideo{
			RoundMessage:      true,
			SupportsStreaming: true,
			Duration:          12.5,
			W:                 720,
			H:                 1280,
			PreloadPrefixSize: 65536,
			VideoStartTs:      1.25,
			VideoCodec:        "h264",
		}
		var buf bin.Buffer
		require.NoError(t, orig.Encode(&buf))
		id, err := buf.PeekID()
		require.NoError(t, err)
		require.Equal(t, uint32(DocumentAttributeVideoTypeID), id)

		var got DocumentAttributeVideo
		require.NoError(t, got.Decode(&buf))
		require.Zero(t, buf.Len())
		require.Equal(t, *orig, got)
	})

	t.Run("UpdateChannelTooLong_L234", func(t *testing.T) {
		orig := &UpdateChannelTooLong{
			ChannelID:   123456789,
			Pts:         77,
			LastMsgID:   888,
			LastMsgDate: 1767100100,
		}
		orig.SetFlags()
		var buf bin.Buffer
		require.NoError(t, orig.Encode(&buf))
		id, err := buf.PeekID()
		require.NoError(t, err)
		require.Equal(t, uint32(UpdateChannelTooLongTypeID), id)

		var got UpdateChannelTooLong
		require.NoError(t, got.Decode(&buf))
		require.Zero(t, buf.Len())
		require.Equal(t, *orig, got)
	})

	t.Run("UserFull_L234", func(t *testing.T) {
		orig := &UserFull{
			Blocked:          true,
			ID:               90001,
			About:            "bio text",
			CommonChatsCount: 3,
			WalletCard: WalletCard{
				Address: "UQtest",
				Balance: 999,
			},
			ShareTheme: &ShareThemeDefault{},
		}
		orig.SetFlags()
		var buf bin.Buffer
		require.NoError(t, orig.Encode(&buf))
		id, err := buf.PeekID()
		require.NoError(t, err)
		require.Equal(t, uint32(UserFullTypeID), id)

		var got UserFull
		require.NoError(t, got.Decode(&buf))
		require.Zero(t, buf.Len())
		require.Equal(t, orig.ID, got.ID)
		require.Equal(t, orig.About, got.About)
		require.Equal(t, orig.WalletCard.Address, got.WalletCard.Address)
		require.Equal(t, orig.WalletCard.Balance, got.WalletCard.Balance)
	})

	t.Run("StarGiftUnique_L234", func(t *testing.T) {
		orig := sampleStarGiftUnique()
		var buf bin.Buffer
		require.NoError(t, orig.Encode(&buf))
		id, err := buf.PeekID()
		require.NoError(t, err)
		require.Equal(t, uint32(StarGiftUniqueTypeID), id)

		var got StarGiftUnique
		require.NoError(t, got.Decode(&buf))
		require.Zero(t, buf.Len())
		require.Equal(t, orig.ID, got.ID)
		require.Equal(t, orig.Title, got.Title)
		require.Equal(t, orig.CraftChancePermille, got.CraftChancePermille)
	})
}

func TestMessageLayer239Decode(t *testing.T) {
	base := sampleRichMessage()

	cases := []struct {
		name        string
		transcribed bool
		timestamps  [][2]int
	}{
		{name: "new_flags_off", transcribed: false, timestamps: nil},
		{name: "transcribed_only", transcribed: true, timestamps: nil},
		{name: "timestamps_empty_vector", transcribed: true, timestamps: [][2]int{}},
		{name: "timestamps_single", transcribed: true, timestamps: [][2]int{{0, 120}}},
		{name: "timestamps_multiple", transcribed: true, timestamps: [][2]int{{0, 120}, {6, 850}, {12, 1940}}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			raw := encodeMessageLayer239Raw(t, base, tc.transcribed, tc.timestamps, nil)
			buf := &bin.Buffer{Buf: raw}

			cls, err := DecodeMessage(buf)
			require.NoError(t, err)
			require.Zero(t, buf.Len())

			got, ok := cls.(*Message)
			require.True(t, ok)
			require.Equal(t, base.ID, got.ID)
			require.Equal(t, base.Message, got.Message)
			require.Equal(t, base.Views, got.Views)
			require.Equal(t, base.Forwards, got.Forwards)
			require.Equal(t, base.PostAuthor, got.PostAuthor)
			require.Equal(t, base.GroupedID, got.GroupedID)
			require.Equal(t, base.TTLPeriod, got.TTLPeriod)
			require.Equal(t, base.SummaryFromLanguage, got.SummaryFromLanguage)
			require.IsType(t, &MessageMediaEmpty{}, got.Media)
			require.Len(t, got.Entities, 1)
			require.False(t, got.Flags2.Has(14))
			require.False(t, got.Flags2.Has(15))

			// 验证解码后再 Encode 仍产生合法的 L234 构造器 ID，且可回环解码。
			var reenc bin.Buffer
			require.NoError(t, got.Encode(&reenc))
			reID, err := reenc.PeekID()
			require.NoError(t, err)
			require.Equal(t, uint32(MessageTypeID), reID)
			var roundTrip Message
			require.NoError(t, roundTrip.Decode(&reenc))
			require.Zero(t, reenc.Len())
			require.Equal(t, base.SummaryFromLanguage, roundTrip.SummaryFromLanguage)
		})
	}
}

func TestDocumentAttributeVideoLayer239Decode(t *testing.T) {
	videoAttr := &DocumentAttributeVideo{
		RoundMessage:      true,
		SupportsStreaming: true,
		Nosound:           true,
		Duration:          45.75,
		W:                 1080,
		H:                 1920,
		PreloadPrefixSize: 131072,
		VideoStartTs:      2.5,
		VideoCodec:        "av01",
	}

	for _, withMeta := range []bool{false, true} {
		name := "display_metadata_off"
		if withMeta {
			name = "display_metadata_on"
		}
		t.Run(name, func(t *testing.T) {
			videoRaw := encodeDocumentAttributeVideoLayer239(t, videoAttr, withMeta)
			var fnBuf bin.Buffer
			require.NoError(t, (&DocumentAttributeFilename{FileName: "clip.mp4"}).Encode(&fnBuf))

			docRaw := encodeDocumentWithRawAttrs(t, &Document{
				ID:            888001,
				AccessHash:    11223344,
				FileReference: []byte{1, 2, 3},
				Date:          1767100200,
				MimeType:      "video/mp4",
				Size:          998877,
				DCID:          4,
			}, videoRaw, fnBuf.Copy())

			buf := &bin.Buffer{Buf: docRaw}
			var got Document
			require.NoError(t, got.Decode(buf))
			require.Zero(t, buf.Len())
			require.Equal(t, int64(888001), got.ID)
			require.Equal(t, 4, got.DCID)
			require.Len(t, got.Attributes, 2)

			gotVideo, ok := got.Attributes[0].(*DocumentAttributeVideo)
			require.True(t, ok)
			require.Equal(t, videoAttr.Duration, gotVideo.Duration)
			require.Equal(t, videoAttr.W, gotVideo.W)
			require.Equal(t, videoAttr.H, gotVideo.H)
			require.Equal(t, videoAttr.VideoCodec, gotVideo.VideoCodec)
			require.False(t, gotVideo.Flags.Has(6))

			gotFn, ok := got.Attributes[1].(*DocumentAttributeFilename)
			require.True(t, ok)
			require.Equal(t, "clip.mp4", gotFn.FileName)
		})
	}
}

func TestUpdateChannelTooLongLayer238And239Decode(t *testing.T) {
	base := &UpdateChannelTooLong{
		ChannelID:   44556677,
		Pts:         1024,
		LastMsgID:   5000,
		LastMsgDate: 1767100300,
	}
	base.SetFlags()
	var baseBare bin.Buffer
	require.NoError(t, base.EncodeBare(&baseBare))

	nestedMsgRaw := encodeMessageLayer239Raw(t, sampleRichMessage(), true, [][2]int{{0, 50}, {4, 300}}, nil)

	tests := []struct {
		name            string
		id              uint32
		withLastMessage bool
		withReadMaxIDs  bool
	}{
		{name: "L238_flags_off", id: UpdateChannelTooLongLayer238TypeID, withLastMessage: false, withReadMaxIDs: false},
		{name: "L238_with_last_message_L239", id: UpdateChannelTooLongLayer238TypeID, withLastMessage: true, withReadMaxIDs: false},
		{name: "L239_flags_off", id: UpdateChannelTooLongLayer239TypeID, withLastMessage: false, withReadMaxIDs: false},
		{name: "L239_all_flags_on", id: UpdateChannelTooLongLayer239TypeID, withLastMessage: true, withReadMaxIDs: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rawBare := baseBare.Copy()
			var extra uint32
			if tc.withLastMessage {
				extra |= 1 << 2
			}
			if tc.withReadMaxIDs {
				extra |= 1 << 3
			}
			rawBare = patchFlagsWord(rawBare, 0, extra)

			var updBuf bin.Buffer
			updBuf.PutID(tc.id)
			updBuf.Put(rawBare)
			if tc.withLastMessage {
				updBuf.Put(nestedMsgRaw)
			}
			if tc.withReadMaxIDs {
				updBuf.PutInt(4990) // read_inbox_max_id
				updBuf.PutInt(4995) // read_outbox_max_id
			}

			// 放入 Updates 容器中并在后方附加第二条 Update，验证零偏移。
			var tailUpd bin.Buffer
			require.NoError(t, (&UpdateReadChannelInbox{
				ChannelID:        44556677,
				MaxID:            5000,
				StillUnreadCount: 0,
				Pts:              1025,
			}).Encode(&tailUpd))

			var outer bin.Buffer
			outer.PutID(UpdatesTypeID)
			outer.PutVectorHeader(2)
			outer.Put(updBuf.Copy())
			outer.Put(tailUpd.Copy())
			outer.PutVectorHeader(0) // users
			outer.PutVectorHeader(0) // chats
			outer.PutInt(1767100301) // date
			outer.PutInt(7)          // seq

			var got Updates
			require.NoError(t, got.Decode(&outer))
			require.Zero(t, outer.Len())
			require.Len(t, got.Updates, 2)
			require.Equal(t, 1767100301, got.Date)
			require.Equal(t, 7, got.Seq)

			gotLong, ok := got.Updates[0].(*UpdateChannelTooLong)
			require.True(t, ok)
			require.Equal(t, base.ChannelID, gotLong.ChannelID)
			require.Equal(t, base.Pts, gotLong.Pts)
			require.Equal(t, base.LastMsgID, gotLong.LastMsgID)
			require.Equal(t, base.LastMsgDate, gotLong.LastMsgDate)
			require.False(t, gotLong.Flags.Has(2))
			require.False(t, gotLong.Flags.Has(3))

			gotTail, ok := got.Updates[1].(*UpdateReadChannelInbox)
			require.True(t, ok)
			require.Equal(t, int64(44556677), gotTail.ChannelID)
			require.Equal(t, 1025, gotTail.Pts)
		})
	}
}

func TestUserFullLayer235DecodeWithNestedWalletCardAndShareTheme(t *testing.T) {
	staked := int64(100000)
	monthly := int64(2500)
	weekAgo := int64(987654)
	pubData := `{"ok":true}`
	chatData := `{"chat":"ready"}`

	walletL239Raw := encodeWalletCardLayer239(t, &WalletCard{
		Address: "UQ_L239_ADDR",
		Balance: 500000,
	}, &staked, &monthly)

	giftL239Raw := encodeStarGiftUniqueLayer239(t, sampleStarGiftUnique(), &weekAgo)
	var shareThemeGiftRaw bin.Buffer
	shareThemeGiftRaw.PutID(ShareThemeGiftTypeID)
	shareThemeGiftRaw.Put(giftL239Raw)

	buildUserFullL235 := func(withWidget bool, withNestedL239 bool) []byte {
		u := &UserFull{
			Blocked:          true,
			CanPinMessage:    true,
			ID:               70001,
			About:            "layer 239 user full",
			CommonChatsCount: 9,
			BotManagerID:     80002,
		}
		u.SetFlags()
		var bare bin.Buffer
		require.NoError(t, u.EncodeBare(&bare))
		rawBare := bare.Copy()

		if withNestedL239 {
			// 在 flags2（wordOffset=1）开启 wallet_card(bit 19) 与 share_theme(bit 27)，并直接拼接两者 wire 字节。
			rawBare = patchFlagsWord(rawBare, 1, (1<<19)|(1<<27))
			rawBare = append(rawBare, walletL239Raw...)
			rawBare = append(rawBare, shareThemeGiftRaw.Copy()...)
		}
		if withWidget {
			rawBare = patchFlagsWord(rawBare, 1, 1<<28)
		}

		var out bin.Buffer
		out.PutID(UserFullLayer235TypeID)
		out.Put(rawBare)
		if withWidget {
			out.Put(encodeBotProfileWidget(true, true, []byte{0xde, 0xad, 0xbe, 0xef}, &pubData, 123456789, &chatData))
		}
		return out.Copy()
	}

	for _, tc := range []struct {
		name           string
		withWidget     bool
		withNestedL239 bool
	}{
		{name: "new_flags_off", withWidget: false, withNestedL239: false},
		{name: "all_flags_on_with_nested_wallet_and_gift", withWidget: true, withNestedL239: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// 包在 UsersUserFull#3b6d152e 容器内，尾部携带 User，验证零偏移。
			var tailUser bin.Buffer
			require.NoError(t, (&UserEmpty{ID: 70001}).Encode(&tailUser))

			var outer bin.Buffer
			outer.PutID(UsersUserFullTypeID)
			outer.Put(buildUserFullL235(tc.withWidget, tc.withNestedL239))
			outer.PutVectorHeader(0) // chats
			outer.PutVectorHeader(1) // users
			outer.Put(tailUser.Copy())

			var got UsersUserFull
			require.NoError(t, got.Decode(&outer))
			require.Zero(t, outer.Len())
			require.Equal(t, int64(70001), got.FullUser.ID)
			require.Equal(t, "layer 239 user full", got.FullUser.About)
			require.Equal(t, int64(80002), got.FullUser.BotManagerID)
			require.False(t, got.FullUser.Flags2.Has(28))
			require.Len(t, got.Users, 1)
			require.Equal(t, int64(70001), got.Users[0].GetID())

			if tc.withNestedL239 {
				wc, ok := got.FullUser.GetWalletCard()
				require.True(t, ok)
				require.Equal(t, "UQ_L239_ADDR", wc.Address)
				require.Equal(t, int64(500000), wc.Balance)
				require.False(t, wc.Flags.Has(2))
				require.False(t, wc.Flags.Has(3))

				st, ok := got.FullUser.GetShareTheme()
				require.True(t, ok)
				stg, ok := st.(*ShareThemeGift)
				require.True(t, ok)
				sgu, ok := stg.Stargift.(*StarGiftUnique)
				require.True(t, ok)
				require.Equal(t, int64(55501), sgu.ID)
				require.Equal(t, "Golden Star", sgu.Title)
				require.False(t, sgu.Flags.Has(22))
			}
		})
	}
}

func TestStarGiftUniqueLayer239Decode(t *testing.T) {
	orig := sampleStarGiftUnique()
	weekAgo := int64(432100)

	for _, tc := range []struct {
		name    string
		weekAgo *int64
	}{
		{name: "flags22_off", weekAgo: nil},
		{name: "flags22_on", weekAgo: &weekAgo},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw := encodeStarGiftUniqueLayer239(t, orig, tc.weekAgo)
			buf := &bin.Buffer{Buf: raw}

			cls, err := DecodeStarGift(buf)
			require.NoError(t, err)
			require.Zero(t, buf.Len())

			got, ok := cls.(*StarGiftUnique)
			require.True(t, ok)
			require.Equal(t, orig.ID, got.ID)
			require.Equal(t, orig.GiftID, got.GiftID)
			require.Equal(t, orig.Title, got.Title)
			require.Equal(t, orig.Slug, got.Slug)
			require.Equal(t, orig.OfferMinStars, got.OfferMinStars)
			require.Equal(t, orig.CraftChancePermille, got.CraftChancePermille)
			require.False(t, got.Flags.Has(22))
		})
	}
}

func TestProductionOuterContainersWithLayer239Payloads(t *testing.T) {
	// 构造含 documentAttributeVideo#34b22519（display_metadata 开启）的视频文档，并内嵌到 message#f901a47e。
	videoAttrRaw := encodeDocumentAttributeVideoLayer239(t, &DocumentAttributeVideo{
		RoundMessage:      true,
		SupportsStreaming: true,
		Duration:          18.25,
		W:                 640,
		H:                 640,
		VideoCodec:        "h264",
	}, true)
	var fnBuf bin.Buffer
	require.NoError(t, (&DocumentAttributeFilename{FileName: "story_vid.mp4"}).Encode(&fnBuf))
	docRaw := encodeDocumentWithRawAttrs(t, &Document{
		ID:            990011,
		AccessHash:    22334455,
		FileReference: []byte{9, 8, 7},
		Date:          1767100500,
		MimeType:      "video/mp4",
		Size:          123456,
		DCID:          4,
	}, videoAttrRaw, fnBuf.Copy())
	mediaRaw := encodeMessageMediaDocumentWithRawDoc(docRaw)

	msgBase := sampleRichMessage()
	msgL239Raw := encodeMessageLayer239Raw(t, msgBase, true, [][2]int{{0, 100}, {5, 650}}, mediaRaw)

	var chatEmptyBuf, userEmptyBuf bin.Buffer
	require.NoError(t, (&ChatEmpty{ID: 20002}).Encode(&chatEmptyBuf))
	require.NoError(t, (&UserEmpty{ID: 10001}).Encode(&userEmptyBuf))

	t.Run("messages.channelMessages#c776ba4e", func(t *testing.T) {
		var buf bin.Buffer
		buf.PutID(MessagesChannelMessagesTypeID)
		buf.PutUint32(0) // flags
		buf.PutInt(300)  // pts
		buf.PutInt(1)    // count
		buf.PutVectorHeader(1)
		buf.Put(msgL239Raw)
		buf.PutVectorHeader(0) // topics
		buf.PutVectorHeader(1)
		buf.Put(chatEmptyBuf.Copy())
		buf.PutVectorHeader(1)
		buf.Put(userEmptyBuf.Copy())

		cls, err := DecodeMessagesMessages(&buf)
		require.NoError(t, err)
		require.Zero(t, buf.Len())

		got, ok := cls.(*MessagesChannelMessages)
		require.True(t, ok)
		require.Equal(t, 300, got.Pts)
		require.Len(t, got.Messages, 1)
		require.Len(t, got.Chats, 1)
		require.Len(t, got.Users, 1)
		require.Equal(t, int64(10001), got.Users[0].GetID())

		gotMsg, ok := got.Messages[0].(*Message)
		require.True(t, ok)
		require.Equal(t, msgBase.SummaryFromLanguage, gotMsg.SummaryFromLanguage)
		mmd, ok := gotMsg.Media.(*MessageMediaDocument)
		require.True(t, ok)
		gotDoc, ok := mmd.Document.(*Document)
		require.True(t, ok)
		require.Equal(t, int64(990011), gotDoc.ID)
		require.Len(t, gotDoc.Attributes, 2)
		require.Equal(t, "story_vid.mp4", gotDoc.Attributes[1].(*DocumentAttributeFilename).FileName)
	})

	t.Run("messages.dialogsSlice#d1747044", func(t *testing.T) {
		var dlgBuf bin.Buffer
		require.NoError(t, (&Dialog{
			Peer:       &PeerChannel{ChannelID: 20002},
			TopMessage: msgBase.ID,
		}).Encode(&dlgBuf))

		var buf bin.Buffer
		buf.PutID(MessagesDialogsSliceTypeID)
		buf.PutUint32(0) // flags
		buf.PutInt(1)    // count
		buf.PutVectorHeader(1)
		buf.Put(dlgBuf.Copy())
		buf.PutVectorHeader(1)
		buf.Put(msgL239Raw)
		buf.PutVectorHeader(1)
		buf.Put(chatEmptyBuf.Copy())
		buf.PutVectorHeader(1)
		buf.Put(userEmptyBuf.Copy())

		cls, err := DecodeMessagesDialogs(&buf)
		require.NoError(t, err)
		require.Zero(t, buf.Len())

		got, ok := cls.(*MessagesDialogsSlice)
		require.True(t, ok)
		require.Equal(t, 1, got.Count)
		require.Len(t, got.Dialogs, 1)
		require.Len(t, got.Messages, 1)
		require.Len(t, got.Chats, 1)
		require.Len(t, got.Users, 1)
		require.Equal(t, msgBase.Views, got.Messages[0].(*Message).Views)
		require.Equal(t, int64(10001), got.Users[0].GetID())
	})

	t.Run("updates.channelDifference#d29de13d", func(t *testing.T) {
		// 同时在 other_updates 中携带 updateChannelTooLong#54dec275（内嵌 message#f901a47e）。
		var ctlBare bin.Buffer
		ctl := &UpdateChannelTooLong{ChannelID: 20002, Pts: 555}
		ctl.SetFlags()
		require.NoError(t, ctl.EncodeBare(&ctlBare))
		ctlRawBare := patchFlagsWord(ctlBare.Copy(), 0, (1<<2)|(1<<3))

		var ctlFull bin.Buffer
		ctlFull.PutID(UpdateChannelTooLongLayer239TypeID)
		ctlFull.Put(ctlRawBare)
		ctlFull.Put(msgL239Raw)
		ctlFull.PutInt(98700)
		ctlFull.PutInt(98765)

		var buf bin.Buffer
		buf.PutID(UpdatesChannelDifferenceTypeID)
		buf.PutUint32(1 << 0) // final=true
		buf.PutInt(556)       // pts
		buf.PutVectorHeader(1)
		buf.Put(msgL239Raw)
		buf.PutVectorHeader(1)
		buf.Put(ctlFull.Copy())
		buf.PutVectorHeader(1)
		buf.Put(chatEmptyBuf.Copy())
		buf.PutVectorHeader(1)
		buf.Put(userEmptyBuf.Copy())

		cls, err := DecodeUpdatesChannelDifference(&buf)
		require.NoError(t, err)
		require.Zero(t, buf.Len())

		got, ok := cls.(*UpdatesChannelDifference)
		require.True(t, ok)
		require.True(t, got.Final)
		require.Equal(t, 556, got.Pts)
		require.Len(t, got.NewMessages, 1)
		require.Len(t, got.OtherUpdates, 1)
		require.Equal(t, int64(20002), got.OtherUpdates[0].(*UpdateChannelTooLong).ChannelID)
		require.Len(t, got.Chats, 1)
		require.Len(t, got.Users, 1)
		require.Equal(t, int64(10001), got.Users[0].GetID())
	})

	t.Run("updates#74ae4240_updateNewChannelMessage#62ba04d9", func(t *testing.T) {
		var updBuf bin.Buffer
		updBuf.PutID(UpdateNewChannelMessageTypeID)
		updBuf.Put(msgL239Raw)
		updBuf.PutInt(901) // pts
		updBuf.PutInt(1)   // pts_count

		var buf bin.Buffer
		buf.PutID(UpdatesTypeID)
		buf.PutVectorHeader(1)
		buf.Put(updBuf.Copy())
		buf.PutVectorHeader(1)
		buf.Put(userEmptyBuf.Copy())
		buf.PutVectorHeader(1)
		buf.Put(chatEmptyBuf.Copy())
		buf.PutInt(1767100600) // date
		buf.PutInt(42)         // seq

		cls, err := DecodeUpdates(&buf)
		require.NoError(t, err)
		require.Zero(t, buf.Len())

		got, ok := cls.(*Updates)
		require.True(t, ok)
		require.Equal(t, 1767100600, got.Date)
		require.Equal(t, 42, got.Seq)
		require.Len(t, got.Updates, 1)
		uncm, ok := got.Updates[0].(*UpdateNewChannelMessage)
		require.True(t, ok)
		require.Equal(t, 901, uncm.Pts)
		require.Equal(t, 1, uncm.PtsCount)
		require.Equal(t, msgBase.PostAuthor, uncm.Message.(*Message).PostAuthor)
		require.Len(t, got.Users, 1)
		require.Len(t, got.Chats, 1)
	})

	t.Run("updateStory#75b3b798_document#8fd4c4d8_video#34b22519", func(t *testing.T) {
		// 构造 StoryItem，内嵌 mediaRaw（含 document#8fd4c4d8 -> documentAttributeVideo#34b22519 + display_metadata），
		// 并在 StoryItem 之后附加字段（privacy / albums）与 Updates 尾部字段以验证零偏移。
		var storyBuf bin.Buffer
		storyBuf.PutID(StoryItemTypeID)
		// flags: caption(bit 0), public(bit 7), albums(bit 19)
		storyBuf.PutUint32((1 << 0) | (1 << 7) | (1 << 19))
		storyBuf.PutInt(777)        // id
		storyBuf.PutInt(1767100700) // date
		storyBuf.PutInt(1767187100) // expire_date
		storyBuf.PutString("dc4 story caption")
		storyBuf.Put(mediaRaw) // media:MessageMedia
		storyBuf.PutVectorHeader(2)
		storyBuf.PutInt(11)
		storyBuf.PutInt(22)

		var updBuf bin.Buffer
		updBuf.PutID(UpdateStoryTypeID)
		require.NoError(t, (&PeerUser{UserID: 556677}).Encode(&updBuf))
		updBuf.Put(storyBuf.Copy())

		cls, err := DecodeUpdate(&updBuf)
		require.NoError(t, err)
		require.Zero(t, updBuf.Len())

		got, ok := cls.(*UpdateStory)
		require.True(t, ok)
		require.Equal(t, int64(556677), got.Peer.(*PeerUser).UserID)

		st, ok := got.Story.(*StoryItem)
		require.True(t, ok)
		require.True(t, st.Public)
		require.Equal(t, 777, st.ID)
		require.Equal(t, "dc4 story caption", st.Caption)
		require.Equal(t, []int{11, 22}, st.Albums)

		mmd, ok := st.Media.(*MessageMediaDocument)
		require.True(t, ok)
		gotDoc, ok := mmd.Document.(*Document)
		require.True(t, ok)
		require.Equal(t, int64(990011), gotDoc.ID)
		require.Len(t, gotDoc.Attributes, 2)
		gotVid, ok := gotDoc.Attributes[0].(*DocumentAttributeVideo)
		require.True(t, ok)
		require.Equal(t, 18.25, gotVid.Duration)
		require.Equal(t, "h264", gotVid.VideoCodec)
		require.Equal(t, "story_vid.mp4", gotDoc.Attributes[1].(*DocumentAttributeFilename).FileName)
	})
}

func TestRegistryMapsContainLayer239CompatIDs(t *testing.T) {
	typesMap := TypesMap()
	ctors := tmap.NewConstructor(TypesConstructorMap())

	expected := map[uint32]string{
		MessageLayer239TypeID:                "message#f901a47e",
		DocumentAttributeVideoLayer239TypeID: "documentAttributeVideo#34b22519",
		UpdateChannelTooLongLayer238TypeID:   "updateChannelTooLong#97926e24",
		UpdateChannelTooLongLayer239TypeID:   "updateChannelTooLong#54dec275",
		UserFullLayer235TypeID:               "userFull#12c774ad",
		StarGiftUniqueLayer239TypeID:         "starGiftUnique#c6f3afb3",
		WalletCardLayer239TypeID:             "wallet.card#20876ce1",
	}

	for id, name := range expected {
		require.Equal(t, name, typesMap[id], "TypesMap mismatch for 0x%x", id)
		obj := ctors.New(id)
		require.NotNil(t, obj, "TypesConstructorMap missing 0x%x", id)
	}

	// 验证通过 TypesConstructorMap 实例化并解码一条 Layer 239 Message。
	msgRaw := encodeMessageLayer239Raw(t, sampleRichMessage(), true, [][2]int{{1, 200}}, nil)
	buf := &bin.Buffer{Buf: msgRaw}
	id, err := buf.PeekID()
	require.NoError(t, err)
	obj := ctors.New(id)
	require.NotNil(t, obj)
	require.NoError(t, obj.Decode(buf))
	require.Zero(t, buf.Len())
	require.Equal(t, 98765, obj.(*Message).ID)
}

func TestLayer239CompatNegativeCases(t *testing.T) {
	const unknownID uint32 = 0xdeadbeef

	assertUnexpectedID := func(t *testing.T, err error, want uint32) {
		t.Helper()
		require.Error(t, err)
		var uerr *bin.UnexpectedIDErr
		require.True(t, errors.As(err, &uerr), "expected *bin.UnexpectedIDErr, got %T: %v", err, err)
		require.Equal(t, want, uerr.ID)
	}

	t.Run("unknown_constructor_id_rejected", func(t *testing.T) {
		mkUnknown := func() *bin.Buffer {
			var b bin.Buffer
			b.PutID(unknownID)
			return &b
		}

		assertUnexpectedID(t, (&Message{}).Decode(mkUnknown()), unknownID)
		assertUnexpectedID(t, (&DocumentAttributeVideo{}).Decode(mkUnknown()), unknownID)
		assertUnexpectedID(t, (&UpdateChannelTooLong{}).Decode(mkUnknown()), unknownID)
		assertUnexpectedID(t, (&UserFull{}).Decode(mkUnknown()), unknownID)
		assertUnexpectedID(t, (&StarGiftUnique{}).Decode(mkUnknown()), unknownID)
		assertUnexpectedID(t, (&WalletCard{}).Decode(mkUnknown()), unknownID)

		_, err := DecodeMessage(mkUnknown())
		assertUnexpectedID(t, err, unknownID)
		_, err = DecodeDocumentAttribute(mkUnknown())
		assertUnexpectedID(t, err, unknownID)
		_, err = DecodeUpdate(mkUnknown())
		assertUnexpectedID(t, err, unknownID)
		_, err = DecodeStarGift(mkUnknown())
		assertUnexpectedID(t, err, unknownID)
	})

	t.Run("unknown_nested_id_rejected", func(t *testing.T) {
		// 1. transcription_timestamps 含未知元素 ID
		var badTS bin.Buffer
		badTS.PutVectorHeader(1)
		badTS.PutID(unknownID)
		badTS.PutInt(0)
		badTS.PutInt(0)
		assertUnexpectedID(t, skipTranscriptionTimestamps(&badTS), unknownID)

		// 2. VideoMessageTrackEventData 未知构造器 ID
		var badEvtData bin.Buffer
		badEvtData.PutID(unknownID)
		assertUnexpectedID(t, skipVideoMessageTrackEventData(&badEvtData), unknownID)

		// 3. VideoMessageShape 未知构造器 ID
		var badShape bin.Buffer
		badShape.PutID(unknownID)
		assertUnexpectedID(t, skipVideoMessageShape(&badShape), unknownID)

		// 4. BotProfileWidget 未知构造器 ID
		var badWidget bin.Buffer
		badWidget.PutID(unknownID)
		assertUnexpectedID(t, skipBotProfileWidget(&badWidget), unknownID)
	})

	t.Run("truncated_payloads_return_error_without_panic", func(t *testing.T) {
		msgRaw := encodeMessageLayer239Raw(t, sampleRichMessage(), true, [][2]int{{0, 100}, {4, 500}}, nil)
		for cut := 0; cut < len(msgRaw); cut++ {
			buf := &bin.Buffer{Buf: bytes.Clone(msgRaw[:cut])}
			_, err := DecodeMessage(buf)
			require.Error(t, err, "expected error for truncated message at %d/%d", cut, len(msgRaw))
		}

		vidRaw := encodeDocumentAttributeVideoLayer239(t, &DocumentAttributeVideo{
			Duration:   5.0,
			W:          320,
			H:          320,
			VideoCodec: "h264",
		}, true)
		for cut := 0; cut < len(vidRaw); cut++ {
			buf := &bin.Buffer{Buf: bytes.Clone(vidRaw[:cut])}
			_, err := DecodeDocumentAttribute(buf)
			require.Error(t, err, "expected error for truncated video attr at %d/%d", cut, len(vidRaw))
		}

		weekAgo := int64(12345)
		giftRaw := encodeStarGiftUniqueLayer239(t, sampleStarGiftUnique(), &weekAgo)
		for cut := 0; cut < len(giftRaw); cut++ {
			buf := &bin.Buffer{Buf: bytes.Clone(giftRaw[:cut])}
			_, err := DecodeStarGift(buf)
			require.Error(t, err, "expected error for truncated starGiftUnique at %d/%d", cut, len(giftRaw))
		}
	})

	t.Run("absurd_vector_counts_rejected_fast", func(t *testing.T) {
		var hugeTS bin.Buffer
		hugeTS.PutID(bin.TypeVector)
		hugeTS.PutInt(0x7fffffff)
		require.Error(t, skipTranscriptionTimestamps(&hugeTS))

		var negTS bin.Buffer
		negTS.PutID(bin.TypeVector)
		negTS.PutInt(-1)
		require.Error(t, skipTranscriptionTimestamps(&negTS))

		var hugeMeta bin.Buffer
		hugeMeta.PutID(videoMessageDisplayMetadataTypeID)
		hugeMeta.PutID(bin.TypeVector)
		hugeMeta.PutInt(0x7fffffff)
		require.Error(t, skipVideoMessageDisplayMetadata(&hugeMeta))
	})
}
