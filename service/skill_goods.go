package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math/rand"
	"mime/multipart"
	"strconv"
	"time"

	xlsx "github.com/360EntSecGroup-Skylar/excelize"
	logging "github.com/sirupsen/logrus"
	"github.com/streadway/amqp"

	"go_gin_mall/dao"
	model2 "go_gin_mall/model"
	"go_gin_mall/pkg/e"
	mq "go_gin_mall/repository/RabbitMQ"
	"go_gin_mall/repository/cache"
	"go_gin_mall/serializer"
)

type SkillGoodsImport struct {
}

// 限购一个
type SkillGoodsService struct {
	SkillGoodsId uint   `json:"skill_goods_id" form:"skill_goods_id"`
	ProductId    uint   `json:"product_id" form:"product_id"`
	BossId       uint   `json:"boss_id" form:"boss_id"`
	AddressId    uint   `json:"address_id" form:"address_id"`
	Key          string `json:"key" form:"key"`
}

// Import 从Excel文件批量导入秒杀商品数据到MySQL
// ctx: 上下文（传递超时控制、链路追踪）
// file: 上传的Excel文件（multipart.File类型，支持HTTP文件上传场景）
// 返回值：序列化后的业务响应（成功/失败状态+提示信息）
func (service *SkillGoodsImport) Import(ctx context.Context, file multipart.File) serializer.Response {
	// 1. 打开Excel文件，解析读取内容
	xlFile, err := xlsx.OpenReader(file)
	if err != nil {
		logging.Info(err)
	}
	code := e.SUCCESS
	rows := xlFile.GetRows("Sheet1")
	length := len(rows[1:])
	skillGoods := make([]*model2.SkillGoods, length, length)
	// 1. 打开Excel文件，解析读取内容
	for index, colCell := range rows {
		if index == 0 {
			continue
		}
		// 解析Excel单元格数据
		pId, _ := strconv.Atoi(colCell[0])             // 商品ID
		bId, _ := strconv.Atoi(colCell[1])             // 商家ID
		num, _ := strconv.Atoi(colCell[3])             // 库存数量
		money, _ := strconv.ParseFloat(colCell[4], 64) // 商品价格
		skillGood := &model2.SkillGoods{
			ProductId: uint(pId),
			BossId:    uint(bId),
			Title:     colCell[2],
			Money:     money,
			Num:       num,
		}
		skillGoods[index-1] = skillGood
	}
	// 3. 批量插入数据库
	err = dao.NewSkillGoodsDao(ctx).CreateByList(skillGoods)
	if err != nil {
		code = e.ERROR
		return serializer.Response{
			Status: code,
			Msg:    e.GetMsg(code),
			Data:   "上传失败",
		}
	}
	return serializer.Response{
		Status: code,
		Msg:    e.GetMsg(code),
	}
}

// InitSkillGoods 初始化秒杀商品缓存
// 核心功能：将MySQL中已存在的秒杀商品数据加载到Redis，供秒杀时快速查询
// ctx: 上下文
// 返回值：错误信息（缓存初始化失败时返回）
// 直接放到这里，初始化秒杀商品信息，将mysql的信息存入redis中
func (service *SkillGoodsService) InitSkillGoods(ctx context.Context) error {
	// 1. 从MySQL查询所有秒杀商品数据
	skillGoods, _ := dao.NewSkillGoodsDao(ctx).ListSkillGoods()
	r := cache.RedisClient
	// 加载到redis（key=SK+秒杀商品ID，field=num/price，value=库存/价格）
	for i := range skillGoods {
		fmt.Println(*skillGoods[i])
		r.HSet(ctx, "SK"+strconv.Itoa(int(skillGoods[i].Id)), "num", skillGoods[i].Num)
		r.HSet(ctx, "SK"+strconv.Itoa(int(skillGoods[i].Id)), "money", skillGoods[i].Money)
	}
	return nil
}

// SkillGoods 秒杀商品核心接口（限购1个）
// 核心流程：校验缓存价格 → 构建秒杀订单信息 → 分布式锁防并发 → 投递MQ异步处理
// ctx: 上下文
// uId: 下单用户ID（从Token解析，确保订单归属）
// 返回值：序列化后的业务响应（秒杀成功/失败状态）
func (service *SkillGoodsService) SkillGoods(ctx context.Context, uId uint) serializer.Response {
	// 1. 从Redis获取秒杀商品价格
	mo, _ := cache.RedisClient.HGet(ctx, "SK"+strconv.Itoa(int(service.SkillGoodsId)), "money").Float64()
	// 2. 构建秒杀订单信息结构体（用于传递给MQ和分布式锁）
	sk := &model2.SkillGood2MQ{
		ProductId:   service.ProductId,
		BossId:      service.BossId,
		UserId:      uId,
		AddressId:   service.AddressId,
		Key:         service.Key,
		Money:       mo,
		SkillGoodId: service.SkillGoodsId,
	}
	// 3. 调用分布式锁执行秒杀（防超卖、防并发重复下单）
	err := RedissonSecKillGoods(ctx, sk)
	if err != nil {
		return serializer.Response{}
	}
	return serializer.Response{}
}

// 加锁,并秒杀商品
// RedissonSecKillGoods 基于Redis的分布式锁实现秒杀防并发
// 核心目的：避免高并发下超卖、重复下单（模拟Redisson锁的核心逻辑）
// 返回值：错误信息（获取锁失败/业务异常）
func RedissonSecKillGoods(ctx context.Context, sk *model2.SkillGood2MQ) error {
	// 构建分布式锁的Key（按商品ID锁定，确保同一商品同一时间仅一个用户秒杀）
	p := strconv.Itoa(int(sk.ProductId))
	uuid := getUuid(p)
	_, err := cache.RedisClient.Del(ctx, p).Result()
	// 尝试获取分布式锁（SetNX：不存在则设置，存在则失败；过期时间3秒：防止死锁）
	lockSuccess, err := cache.RedisClient.SetNX(ctx, p, uuid, time.Second*3).Result()
	if err != nil || !lockSuccess {
		fmt.Println("get lock fail", err)
		return errors.New("get lock fail")
	} else {
		fmt.Println("get lock success")
	}
	//投递秒杀订单信息到MQ，异步处理后续流程（
	_ = SendSecKillGoodsToMQ(sk)
	// 释放分布式锁
	value, _ := cache.RedisClient.Get(ctx, p).Result()
	if value == uuid { // compare value,if equal then del
		_, err := cache.RedisClient.Del(ctx, p).Result()
		if err != nil {
			fmt.Println("unlock fail")
			return nil
		} else {
			fmt.Println("unlock success")
		}
	}
	return nil
}

// 传送到MQ
// SendSecKillGoodsToMQ 将秒杀订单信息投递到RabbitMQ
// 核心目的：异步处理秒杀后续流程（创建订单、扣减库存、发送通知），提升秒杀接口响应速度
// sk: 秒杀订单信息结构体
// 返回值：错误信息（MQ连接/投递失败）
func SendSecKillGoodsToMQ(sk *model2.SkillGood2MQ) error {
	// 1. 基于全局RabbitMQ连接创建通道
	ch, err := mq.RabbitMQ.Channel()
	if err != nil {
		err = errors.New("rabbitMQ err:" + err.Error())
		return err
	}
	q, err := ch.QueueDeclare("skill_goods", true, false, false, false, nil)
	if err != nil {
		err = errors.New("rabbitMQ err:" + err.Error())
		return err
	}
	//将秒杀订单结构体序列化为JSON字符串
	body, _ := json.Marshal(sk)
	//投递消息到MQ队列
	err = ch.Publish("", q.Name, false, false, amqp.Publishing{
		DeliveryMode: amqp.Persistent,
		ContentType:  "application/json",
		Body:         body,
	})
	if err != nil {
		err = errors.New("rabbitMQ err:" + err.Error())
		return err
	}
	log.Printf("Sent %s", body)
	return nil
}

// getUuid 生成分布式锁的唯一标识（UUID）
// 核心逻辑：随机字符串 + 商品ID，确保同一商品不同用户的锁标识唯一
// gid: 商品ID（字符串类型）
// 返回值：唯一锁标识字符串
func getUuid(gid string) string {
	codeLen := 8
	// 1. 定义原始字符串
	rawStr := "jkwangagDGFHGSERKILMJHSNOPQR546413890_"
	// 2. 定义一个buf，并且将buf交给bytes往buf中写数据
	buf := make([]byte, 0, codeLen)
	b := bytes.NewBuffer(buf)
	// 随机从中获取
	rand.Seed(time.Now().UnixNano())
	for rawStrLen := len(rawStr); codeLen > 0; codeLen-- {
		randNum := rand.Intn(rawStrLen)
		b.WriteByte(rawStr[randNum])
	}
	return b.String() + gid
}

// 取消订单的操作,redis的商品回退
