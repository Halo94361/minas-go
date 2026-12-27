package main

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"minas-go/internal/nas"
)

func runPeriodProbe(ctx context.Context, client *nas.Client) {
	fmt.Println("======== member_timeline period 探测 ========")
	for _, period := range []string{"day", "week", "month", "year"} {
		tl, err := client.GetMemberTimeline(ctx, nas.TimelineRequest{
			UUID:     "1",
			Period:   period,
			Timezone: nas.LocalTimezoneSeconds(time.Now()),
		})
		if err != nil {
			fmt.Printf("period=%s 错误: %v\n", period, err)
			continue
		}
		fmt.Printf("period=%s 成功 组数=%d", period, len(tl.Timeline))
		if len(tl.Timeline) > 0 {
			first := tl.Timeline[0]
			sec, ok := first.Seconds()
			tStr := time.Time{}
			if ok {
				tStr = time.Unix(sec, 0).UTC()
			}
			fmt.Printf(" 首组 t=%s(UTC %s) n=%d a=%s", first.Date(), tStr.Format("2006-01-02 15:04"), first.N, first.AreaText())
		}
		fmt.Println()
	}
}

func runRangeProbe(ctx context.Context, client *nas.Client) {
	tl, err := client.GetMemberTimeline(ctx, nas.TimelineRequest{UUID: "1", Period: "day", Timezone: nas.LocalTimezoneSeconds(time.Now())})
	if err != nil || len(tl.Timeline) < 5 {
		fmt.Println("range probe timeline err:", err)
		return
	}
	// 取 11 个日期连续范围，统计期望总张数
	days := tl.Timeline[:11]
	total := 0
	for _, d := range days {
		total += d.N
	}
	firstSec, _ := days[0].Seconds()
	loc := time.Local
	t0 := time.Unix(firstSec, 0).In(loc)
	endOfDay := time.Date(t0.Year(), t0.Month(), t0.Day(), 23, 59, 59, 999000000, loc)
	offset := strconv.FormatInt(endOfDay.UnixMilli(), 10) + "999"

	photos, err := client.ListMember(ctx, nas.ListMemberRequest{UUID: "1", Offset: offset, Count: total})
	fmt.Printf("跨天范围探测: 期望 %d 张（%d 天），实际返回 %d 张 err=%v\n", total, len(days), len(photos), err)
	if len(photos) > 0 {
		firstPhoto := photos[0]
		lastPhoto := photos[len(photos)-1]
		fmt.Printf("  首张照片时间微秒=%s 末张时间微秒=%s（期望区间约 [%d000000, %d999999999]）\n",
			firstPhoto.ShotTime, lastPhoto.ShotTime, firstSec-11*86400, endOfDay.Unix())
	}
}
