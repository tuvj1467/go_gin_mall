package model

import (
	"context"
	"strconv"
	"time"

	"go_gin_mall/repository/cache"

	"github.com/jinzhu/gorm"
)

// 商品模型
type Product struct {
	gorm.Model
	Name          string `gorm:"size:255;index"`
	CategoryID    uint   `gorm:"not null"`
	Title         string
	Info          string `gorm:"size:1000"`
	ImgPath       string
	Price         string
	DiscountPrice string
	OnSale        bool `gorm:"default:false"`
	Num           int
	BossID        uint
	BossName      string
	BossAvatar    string
}

// View 获取点击数
func (product *Product) View() uint64 {
	//  创建带 3 秒超时的 Context（避免 Redis 阻塞）
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel() // 函数结束释放资源，防止内存泄漏

	// 补充 ctx 作为第一个参数
	countStr, err := cache.RedisClient.Get(ctx, cache.ProductViewKey(product.ID)).Result()
	if err != nil {

		return 0
	}

	count, err := strconv.ParseUint(countStr, 10, 64)
	if err != nil {
		return 0
	}
	return count
}

// AddView 商品浏览量增加
func (product *Product) AddView() error {
	// 创建带 3 秒超时的 Context
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	//  补充 ctx 参数
	if err := cache.RedisClient.Incr(ctx, cache.ProductViewKey(product.ID)).Err(); err != nil {
		return err
	}

	// 补充 ctx 参数（注意：第三个参数是成员值，这里 product.ID 转字符串）
	if err := cache.RedisClient.ZIncrBy(
		ctx,
		cache.RankKey,
		1,                             // 增量值
		strconv.Itoa(int(product.ID)), // 成员（商品ID转字符串）
	).Err(); err != nil {
		return err
	}

	return nil
}
