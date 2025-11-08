package main

import (
	"fmt"
	conf "go_gin_mall/config"
	"go_gin_mall/dao"
	util "go_gin_mall/pkg/utils"
	"go_gin_mall/repository/cache"
	routes "go_gin_mall/routers"
)

func main() {
	// Ek1+Ep1==Ek2+Ep2

	loading()
	r := routes.NewRouter()
	_ = r.Run(conf.HttpPort)
}

func loading() {
	conf.Init()
	dao.InitMySQL()
	// 在init.go的InitMySQL()中添加
	fmt.Println("MySQL配置：", conf.DbHost, conf.DbPort, conf.DbPassWord)
	cache.InitCache()
	//rabbitmq.InitRabbitMQ() // 如果需要接入RabbitMQ可以打开这个注释
	//es.InitEs()             // 如果需要接入ELK可以打开这个注释
	util.InitLog() // 如果接入ELK请进入这个func打开注释
	fmt.Println("加载配置完成...")

}
