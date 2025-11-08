package mq

import (
	"strings"

	"github.com/streadway/amqp"

	conf "go_gin_mall/config"
)

// RabbitMQ rabbitMQ链接单例
var RabbitMQ *amqp.Connection

// InitRabbitMQ 在中间件中初始化rabbitMQ链接
func InitRabbitMQ() {
	pathRabbitMQ := strings.Join([]string{conf.RabbitMQ, "://", conf.RabbitMQUser, ":", conf.RabbitMQPassWord, "@", conf.RabbitMQHost, ":", conf.RabbitMQPort, "/"}, "")
	conn, err := amqp.Dial(pathRabbitMQ)
	if err != nil {
		panic(err)
	}
	RabbitMQ = conn
}
