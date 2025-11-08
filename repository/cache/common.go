package cache

import (
	"context"
	"strconv"

	"github.com/redis/go-redis/v9"
	logging "github.com/sirupsen/logrus"

	conf "go_gin_mall/config"
)

// RedisClient Redis缓存客户端单例
var RedisClient *redis.Client

// InitCache 在中间件中初始化redis链接  防止循环导包，所以放在这里
func InitCache() {
	Redis()
}

// Redis 在中间件中初始化redis链接
func Redis() {
	db, _ := strconv.ParseUint(conf.RedisDbName, 10, 64)
	client := redis.NewClient(&redis.Options{
		Addr:     conf.RedisAddr,
		Password: conf.RedisPw,
		DB:       int(db),
	})
	ctx := context.Background() // 根 Context，无超时（初始化场景无需超时）
	_, err := client.Ping(ctx).Result()
	if err != nil {
		logging.Info(err)
		panic(err)
	}
	RedisClient = client
}
