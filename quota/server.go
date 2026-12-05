package quota

import (
	"context"
	"log/slog"
	"time"

	mqtt "github.com/eclipse/paho.mqtt.golang"
	"github.com/twiglab/h2o/clog/wal"
	"github.com/twiglab/h2o/dbcli/ent"
	"github.com/twiglab/h2o/proto"
)

const GeneralDataTopic = "h2o/data/#"

type ChargeServer struct {
	DBx *DBx

	MCli   mqtt.Client
	Sender Sender

	WhiteList WhiteList

	WAL    *wal.WAL
	Logger *slog.Logger
}

func (s *ChargeServer) doStatusOff(ctx context.Context, md Meter, vc *ent.Top) error {
	if md.Data.DataValue < vc.Top {
		// 在断开状态，小于限额，发送合闸消息，开
		s.WAL.WriteLogContext(ctx,
			wal.String("top.code", vc.Code),
			wal.Int64("top", vc.Top), wal.Int64("dataValue", md.Data.DataValue),
			wal.String("code", md.Code), wal.String("type", md.Type),
			wal.String("onoff", proto.ON), // 超出限额，正常合闸操作
			wal.String("msg", "合闸"),
			wal.Int("status", vc.Status),
			wal.Int64("opt", md.Data.OptStatus),
		)

		_ = vc.Update().SetStatus(STATUS_BEGIN).SetStartTime(time.Now()).Exec(ctx)

		ot := newOnOffMessage(md, vc, proto.ON)
		return s.Sender.SendData(ctx, ot)
	}

	if vc.Status == STATUS_END {
		return nil
	}

	// 强制同步状态
	return vc.Update().
		SetStatus(STATUS_END).
		SetEndStock(md.Data.DataValue).
		SetEndTime(time.Now()).
		Exec(ctx)
}

func (s *ChargeServer) doStatusOn(ctx context.Context, md Meter, vc *ent.Top) error {
	if vc.Top < md.Data.DataValue {
		// 超额, 拉闸断开，关
		s.WAL.WriteLogContext(ctx,
			wal.String("top.code", vc.Code),
			wal.Int64("top", vc.Top), wal.Int64("dataValue", md.Data.DataValue),
			wal.String("code", md.Code), wal.String("type", md.Type),
			wal.String("onoff", proto.OFF), // 超出限额，正常拉闸操作
			wal.String("msg", "拉闸"),
			wal.Int("status", vc.Status),
			wal.Int64("opt", md.Data.OptStatus),
		)

		_ = vc.Update().SetStatus(STATUS_END).SetEndTime(time.Now()).SetEndStock(md.Data.DataValue).Exec(ctx)

		// 断开
		ot := newOnOffMessage(md, vc, proto.OFF)
		return s.Sender.SendData(ctx, ot)
	}

	if vc.Status == STATUS_BEGIN {
		return nil
	}

	// 强制同步状态
	return vc.Update().
		SetStatus(STATUS_BEGIN).
		SetStartTime(time.Now()).
		Exec(ctx)
}

func (s *ChargeServer) charge(ctx context.Context, md Meter) error {
	if md.Data.OptStatus == proto.OPT_STATUS_UNKNOW {
		s.Logger.DebugContext(ctx, "status unknow", slog.Any("meter", md))
		return nil
	}

	vc, err := s.DBx.LoadLast(ctx, md.Code, md.Pos.Project)
	if ent.IsNotFound(err) {
		// 没找到限额，默认不计费
		s.Logger.DebugContext(ctx, "record not found", slog.Any("meter", md))
		return nil
	}

	// 其他错误
	if ent.MaskNotFound(err) != nil {
		s.Logger.ErrorContext(ctx, "loadLast error", slog.Any("meter", md), slog.Any("error", err))
		return err
	}

	// 注意： 即便状态为 STATUS_END 也是要继续执行的
	// 是否开关，完全由限额决定
	switch md.Data.OptStatus {
	case proto.OPT_STATUS_OFF:
		//  拉闸(关闭)状态
		return s.doStatusOff(ctx, md, vc)
	case proto.OPT_STATUS_ON:
		//  合闸(打开)状态
		return s.doStatusOn(ctx, md, vc)
	}

	// 程序不应该运行到这里
	s.Logger.ErrorContext(ctx, "unknow status", slog.Any("meter", md))
	return nil
}

func MsgHandle(s *ChargeServer) mqtt.MessageHandler {
	return func(cli mqtt.Client, msg mqtt.Message) {
		if msg.Retained() {
			return
		}
		// h2o/data/909/909_32/E
		// 0    1   2    3     4
		parts, err := proto.TopicPart(msg.Topic(), proto.TOPIC_LEN_DATA)
		if err != nil {
			return
		}

		if !s.WhiteList.AllowLite(parts[3], parts[4]) {
			return
		}

		var em Meter
		if err := em.UnmarshalBinary(msg.Payload()); err != nil {
			s.Logger.Error("unmarshal error", slog.Any("error", err))
			return
		}

		// topic 的 box/code/type 必须与 payload 一致
		if parts[2] != em.Gateway.Code || parts[3] != em.Code || parts[4] != em.Type {
			s.Logger.Error("topic/payload mismatch",
				slog.String("topic", msg.Topic()),
				slog.String("p.code", em.Code),
				slog.String("p.type", em.Type),
				slog.String("p.gateway", em.Gateway.Code))
			return
		}

		// 协程处理
		go func(meter Meter) {
			if err := s.charge(context.Background(), meter); err != nil {
				s.Logger.Error("quota error", slog.Any("raw", meter), slog.Any("error", err))
			}
		}(em)

	}
}
