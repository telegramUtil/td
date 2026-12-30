package tg

import (
	"fmt"
	"io"

	"github.com/gotd/td/bin"
)

// Layer 238/239 兼容构造器 ID（TD-1230-1036-B1）。
// 仅用于解码端兼容服务端高版本响应；所有编码路径与既有的 Layer 234 TypeID 常量及 Layer=234 保持不变。
const (
	// MessageLayer239TypeID 为 Layer 239 的 message#f901a47e 构造器 ID（api.tl:126）。
	MessageLayer239TypeID = 0xf901a47e
	// DocumentAttributeVideoLayer239TypeID 为 Layer 239 的 documentAttributeVideo#34b22519 构造器 ID（api.tl:676）。
	DocumentAttributeVideoLayer239TypeID = 0x34b22519
	// UpdateChannelTooLongLayer238TypeID 为 Layer 238 的 updateChannelTooLong#97926e24 构造器 ID（api-l238.tl:353）。
	UpdateChannelTooLongLayer238TypeID = 0x97926e24
	// UpdateChannelTooLongLayer239TypeID 为 Layer 239 的 updateChannelTooLong#54dec275 构造器 ID（api.tl:353）。
	UpdateChannelTooLongLayer239TypeID = 0x54dec275
	// UserFullLayer235TypeID 为 Layer 235–239 的 userFull#12c774ad 构造器 ID（api.tl:278）。
	UserFullLayer235TypeID = 0x12c774ad
	// StarGiftUniqueLayer239TypeID 为 Layer 239 的 starGiftUnique#c6f3afb3 构造器 ID（api.tl:2011）。
	StarGiftUniqueLayer239TypeID = 0xc6f3afb3
	// WalletCardLayer239TypeID 为 Layer 239 的 wallet.card#20876ce1 构造器 ID（api.tl:2400，由 UserFull.wallet_card 嵌套引用）。
	WalletCardLayer239TypeID = 0x20876ce1
)

// Layer 239 新增嵌套子构造器 ID（严格按 tdesktop Layer 239 api.tl 核对）。
const (
	// transcriptionTimestamp#c1032f2 offset:int time_ms:int = TranscriptionTimestamp (api.tl:2505)
	transcriptionTimestampTypeID = 0x0c1032f2

	// rect#2dc04837 x:int y:int w:int h:int = Rect (api.tl:2486)
	rectTypeID = 0x2dc04837
	// videoMessageMappedTrack#c5f46c2a rect:Rect = VideoMessageMappedTrack (api.tl:2488)
	videoMessageMappedTrackTypeID = 0xc5f46c2a
	// VideoMessageShape 全部 4 个构造器 (api.tl:2490-2493)
	videoMessageShapeCircleTypeID   = 0xeb155c78
	videoMessageShapeHeartTypeID    = 0xdb716a17
	videoMessageShapeHexagonTypeID  = 0x3f7eac83
	videoMessageShapeSquircleTypeID = 0xe7d6141a
	// VideoMessageTrackEventData 全部 5 个构造器 (api.tl:2495-2499)
	videoMessageTrackEventDataTrackMapTypeID  = 0xeca706e7
	videoMessageTrackEventDataLayoutTypeID    = 0x5617ad8a
	videoMessageTrackEventDataShapeTypeID     = 0x1792bf72
	videoMessageTrackEventDataPipMoveTypeID   = 0xd0f23e7c
	videoMessageTrackEventDataPipCornerTypeID = 0x2423aeb9
	// videoMessageTrackEvent#bf7291fb flags:# instant:flags.0?true pts:long data:VideoMessageTrackEventData (api.tl:2501)
	videoMessageTrackEventTypeID = 0xbf7291fb
	// videoMessageDisplayMetadata#d42e08eb events:Vector<VideoMessageTrackEvent> (api.tl:2503)
	videoMessageDisplayMetadataTypeID = 0xd42e08eb

	// botProfileWidget#7c1a8022 flags:# can_query:flags.0?true background_query:flags.1?true
	//   payload:bytes public_data:flags.2?string public_data_hash:flags.2?long chat_data:flags.3?string (api.tl:2437)
	botProfileWidgetTypeID = 0x7c1a8022
)

// skipTranscriptionTimestamps 严格按 wire 布局消费 message#f901a47e 的
// transcription_timestamps:flags2.15?Vector<TranscriptionTimestamp> 字段。
func skipTranscriptionTimestamps(b *bin.Buffer) error {
	headerLen, err := b.VectorHeader()
	if err != nil {
		return err
	}
	// 每个 transcriptionTimestamp#c1032f2 固定为 12 字节（id:4 + offset:4 + time_ms:4）。
	const minElementSize = bin.Word * 3
	if headerLen > b.Len()/minElementSize {
		return io.ErrUnexpectedEOF
	}
	for idx := 0; idx < headerLen; idx++ {
		if err := b.ConsumeID(transcriptionTimestampTypeID); err != nil {
			return fmt.Errorf("element %d: %w", idx, err)
		}
		if _, err := b.Int(); err != nil {
			return fmt.Errorf("element %d offset: %w", idx, err)
		}
		if _, err := b.Int(); err != nil {
			return fmt.Errorf("element %d time_ms: %w", idx, err)
		}
	}
	return nil
}

// decodeDocumentAttributeVideoLayer239 解码 Layer 239 的 documentAttributeVideo#34b22519。
func (d *DocumentAttributeVideo) decodeLayer239(b *bin.Buffer) error {
	if err := d.DecodeBare(b); err != nil {
		return err
	}
	if d.Flags.Has(6) {
		if err := skipVideoMessageDisplayMetadata(b); err != nil {
			return fmt.Errorf("unable to decode documentAttributeVideo#34b22519: field display_metadata: %w", err)
		}
		// 清除 Layer 234 未定义的 flag 位，确保后续若重新 Encode 仍输出合法 Layer 234 布局。
		d.Flags.Unset(6)
	}
	return nil
}

func skipVideoMessageDisplayMetadata(b *bin.Buffer) error {
	if err := b.ConsumeID(videoMessageDisplayMetadataTypeID); err != nil {
		return err
	}
	headerLen, err := b.VectorHeader()
	if err != nil {
		return err
	}
	// 每个 videoMessageTrackEvent#bf7291fb 最小 20 字节（id:4 + flags:4 + pts:8 + data.id:4）。
	const minEventSize = bin.Word * 5
	if headerLen > b.Len()/minEventSize {
		return io.ErrUnexpectedEOF
	}
	for idx := 0; idx < headerLen; idx++ {
		if err := skipVideoMessageTrackEvent(b); err != nil {
			return fmt.Errorf("event %d: %w", idx, err)
		}
	}
	return nil
}

func skipVideoMessageTrackEvent(b *bin.Buffer) error {
	if err := b.ConsumeID(videoMessageTrackEventTypeID); err != nil {
		return err
	}
	var flags bin.Fields
	if err := flags.Decode(b); err != nil {
		return fmt.Errorf("field flags: %w", err)
	}
	// instant:flags.0?true 为纯布尔位，无额外 wire 字节。
	if _, err := b.Long(); err != nil {
		return fmt.Errorf("field pts: %w", err)
	}
	if err := skipVideoMessageTrackEventData(b); err != nil {
		return fmt.Errorf("field data: %w", err)
	}
	return nil
}

func skipVideoMessageTrackEventData(b *bin.Buffer) error {
	id, err := b.PeekID()
	if err != nil {
		return err
	}
	switch id {
	case videoMessageTrackEventDataTrackMapTypeID:
		b.Skip(bin.Word)
		var flags bin.Fields
		if err := flags.Decode(b); err != nil {
			return fmt.Errorf("track_map flags: %w", err)
		}
		if err := skipVideoMessageMappedTrack(b); err != nil {
			return fmt.Errorf("track_map primary: %w", err)
		}
		if flags.Has(0) {
			if err := skipVideoMessageMappedTrack(b); err != nil {
				return fmt.Errorf("track_map secondary: %w", err)
			}
		}
		return nil
	case videoMessageTrackEventDataLayoutTypeID:
		b.Skip(bin.Word)
		var flags bin.Fields
		if err := flags.Decode(b); err != nil {
			return fmt.Errorf("layout flags: %w", err)
		}
		// swapped:flags.0?true, pip:flags.1?true 均为纯布尔位。
		return nil
	case videoMessageTrackEventDataShapeTypeID:
		b.Skip(bin.Word)
		return skipVideoMessageShape(b)
	case videoMessageTrackEventDataPipMoveTypeID:
		b.Skip(bin.Word)
		if _, err := b.Int(); err != nil {
			return fmt.Errorf("pip_move x: %w", err)
		}
		if _, err := b.Int(); err != nil {
			return fmt.Errorf("pip_move y: %w", err)
		}
		return nil
	case videoMessageTrackEventDataPipCornerTypeID:
		b.Skip(bin.Word)
		var flags bin.Fields
		if err := flags.Decode(b); err != nil {
			return fmt.Errorf("pip_corner flags: %w", err)
		}
		// left:flags.0?true, bottom:flags.1?true 均为纯布尔位。
		return nil
	default:
		return bin.NewUnexpectedID(id)
	}
}

func skipVideoMessageMappedTrack(b *bin.Buffer) error {
	if err := b.ConsumeID(videoMessageMappedTrackTypeID); err != nil {
		return err
	}
	return skipRect(b)
}

func skipRect(b *bin.Buffer) error {
	if err := b.ConsumeID(rectTypeID); err != nil {
		return err
	}
	for i := 0; i < 4; i++ {
		if _, err := b.Int(); err != nil {
			return err
		}
	}
	return nil
}

func skipVideoMessageShape(b *bin.Buffer) error {
	id, err := b.PeekID()
	if err != nil {
		return err
	}
	switch id {
	case videoMessageShapeCircleTypeID,
		videoMessageShapeHeartTypeID,
		videoMessageShapeHexagonTypeID,
		videoMessageShapeSquircleTypeID:
		b.Skip(bin.Word)
		return nil
	default:
		return bin.NewUnexpectedID(id)
	}
}

// decodeLayer238Or239 解码 Layer 238（#97926e24）或 Layer 239（#54dec275）的 UpdateChannelTooLong。
func (u *UpdateChannelTooLong) decodeLayer238Or239(b *bin.Buffer, hasReadMaxIDs bool) error {
	if err := u.DecodeBare(b); err != nil {
		return err
	}
	if u.Flags.Has(2) {
		// last_message:flags.2?Message 递归复用支持 Layer 239 的 DecodeMessage。
		if _, err := DecodeMessage(b); err != nil {
			return fmt.Errorf("unable to decode updateChannelTooLong: field last_message: %w", err)
		}
		u.Flags.Unset(2)
	}
	if hasReadMaxIDs && u.Flags.Has(3) {
		if _, err := b.Int(); err != nil {
			return fmt.Errorf("unable to decode updateChannelTooLong#54dec275: field read_inbox_max_id: %w", err)
		}
		if _, err := b.Int(); err != nil {
			return fmt.Errorf("unable to decode updateChannelTooLong#54dec275: field read_outbox_max_id: %w", err)
		}
		u.Flags.Unset(3)
	}
	return nil
}

// decodeLayer235 解码 Layer 235–239 的 userFull#12c774ad。
func (u *UserFull) decodeLayer235(b *bin.Buffer) error {
	if err := u.DecodeBare(b); err != nil {
		return err
	}
	if u.Flags2.Has(28) {
		if err := skipBotProfileWidget(b); err != nil {
			return fmt.Errorf("unable to decode userFull#12c774ad: field bot_profile_widget: %w", err)
		}
		u.Flags2.Unset(28)
	}
	return nil
}

func skipBotProfileWidget(b *bin.Buffer) error {
	if err := b.ConsumeID(botProfileWidgetTypeID); err != nil {
		return err
	}
	var flags bin.Fields
	if err := flags.Decode(b); err != nil {
		return fmt.Errorf("field flags: %w", err)
	}
	// can_query:flags.0?true, background_query:flags.1?true 均为纯布尔位。
	if _, err := b.Bytes(); err != nil {
		return fmt.Errorf("field payload: %w", err)
	}
	if flags.Has(2) {
		if _, err := b.String(); err != nil {
			return fmt.Errorf("field public_data: %w", err)
		}
		if _, err := b.Long(); err != nil {
			return fmt.Errorf("field public_data_hash: %w", err)
		}
	}
	if flags.Has(3) {
		if _, err := b.String(); err != nil {
			return fmt.Errorf("field chat_data: %w", err)
		}
	}
	return nil
}

// decodeLayer239 解码 Layer 239 的 starGiftUnique#c6f3afb3。
func (s *StarGiftUnique) decodeLayer239(b *bin.Buffer) error {
	if err := s.DecodeBare(b); err != nil {
		return err
	}
	if s.Flags.Has(22) {
		if _, err := b.Long(); err != nil {
			return fmt.Errorf("unable to decode starGiftUnique#c6f3afb3: field value_week_ago_usd_amount: %w", err)
		}
		s.Flags.Unset(22)
	}
	return nil
}

// decodeLayer239 解码 Layer 239 的 wallet.card#20876ce1（UserFull.wallet_card 嵌套引用）。
func (c *WalletCard) decodeLayer239(b *bin.Buffer) error {
	if err := c.DecodeBare(b); err != nil {
		return err
	}
	if c.Flags.Has(2) {
		if _, err := b.Long(); err != nil {
			return fmt.Errorf("unable to decode wallet.card#20876ce1: field staked_balance: %w", err)
		}
		c.Flags.Unset(2)
	}
	if c.Flags.Has(3) {
		if _, err := b.Long(); err != nil {
			return fmt.Errorf("unable to decode wallet.card#20876ce1: field monthly_profit: %w", err)
		}
		c.Flags.Unset(3)
	}
	return nil
}
