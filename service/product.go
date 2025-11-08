package service

import (
	"context"
	"mime/multipart"
	"strconv"
	"sync"

	logging "github.com/sirupsen/logrus"

	conf "go_gin_mall/config"
	"go_gin_mall/consts"
	dao2 "go_gin_mall/dao"
	model2 "go_gin_mall/model"
	"go_gin_mall/pkg/e"
	util "go_gin_mall/pkg/utils"
	"go_gin_mall/serializer"
)

// 更新商品的服务
type ProductService struct {
	ID            uint   `form:"id" json:"id"`
	Name          string `form:"name" json:"name"`
	CategoryID    int    `form:"category_id" json:"category_id"`
	Title         string `form:"title" json:"title" `
	Info          string `form:"info" json:"info" `
	ImgPath       string `form:"img_path" json:"img_path"`
	Price         string `form:"price" json:"price"`
	DiscountPrice string `form:"discount_price" json:"discount_price"`
	OnSale        bool   `form:"on_sale" json:"on_sale"`
	Num           int    `form:"num" json:"num"`
	model2.BasePage
}

type ListProductImgService struct {
}

// 商品
// Show 展示商品详情
// ctx: 上下文对象，用于传递请求上下文（如超时控制、日志追踪等）
// id: 商品ID的字符串形式
// 返回值：serializer.Response 包含状态码、数据、消息的统一响应结构
func (service *ProductService) Show(ctx context.Context, id string) serializer.Response {
	code := e.SUCCESS

	// 将字符串ID转换为uint类型
	pId, _ := strconv.Atoi(id)

	// 初始化商品DAO（数据访问对象）
	productDao := dao2.NewProductDao(ctx)
	// 通过ID查询商品信息
	product, err := productDao.GetProductById(uint(pId))
	if err != nil {
		logging.Info(err)      // 记录错误日志
		code = e.ErrorDatabase // 设置数据库错误状态码
		return serializer.Response{
			Status: code,
			Msg:    e.GetMsg(code), // 根据状态码获取对应消息
			Error:  err.Error(),
		}
	}

	// 返回成功响应，包含序列化后的商品信息
	return serializer.Response{
		Status: code,
		Data:   serializer.BuildProduct(product), // 序列化商品数据
		Msg:    e.GetMsg(code),
	}
}

// 创建商品
// Create 创建商品
// ctx: 上下文对象
// uId: 商家用户ID（商品创建者）
// files: 上传的商品图片文件列表（第一个文件作为封面图）
// 返回值：serializer.Response 统一响应结构
func (service *ProductService) Create(ctx context.Context, uId uint, files []*multipart.FileHeader) serializer.Response {
	var boss *model2.User // 商家信息
	var err error
	code := e.SUCCESS // 默认状态为成功

	// 获取商家用户信息
	userDao := dao2.NewUserDao(ctx)
	boss, _ = userDao.GetUserById(uId)
	// 以第一张作为封面图
	tmp, _ := files[0].Open()

	// 图片存储路径
	var path string
	// 根据配置的上传模式（本地存储/OSS）处理图片上传
	if conf.UploadModel == consts.UploadModelLocal {
		path, err = util.UploadProductToLocalStatic(tmp, uId, service.Name)
	} else {
		// OSS存储：上传到七牛云OSS
		path, err = util.UploadToQiNiu(tmp, files[0].Size)
	}
	if err != nil {
		code = e.ErrorUploadFile
		return serializer.Response{
			Status: code,
			Data:   e.GetMsg(code),
			Error:  path,
		}
	}
	// 构建商品模型
	product := &model2.Product{
		Name:          service.Name,
		CategoryID:    uint(service.CategoryID),
		Title:         service.Title,
		Info:          service.Info,
		ImgPath:       path,
		Price:         service.Price,
		DiscountPrice: service.DiscountPrice,
		Num:           service.Num,
		OnSale:        true,
		BossID:        uId,
		BossName:      boss.UserName,
		BossAvatar:    boss.Avatar,
	}
	// 保存商品到数据库
	productDao := dao2.NewProductDao(ctx)
	err = productDao.CreateProduct(product)
	if err != nil {
		logging.Info(err)
		code = e.ErrorDatabase
		return serializer.Response{
			Status: code,
			Msg:    e.GetMsg(code),
			Error:  err.Error(),
		}
	}

	// 使用WaitGroup并发处理剩余图片的上传（提高效率）
	wg := new(sync.WaitGroup)
	wg.Add(len(files))
	for index, file := range files {
		num := strconv.Itoa(index)
		productImgDao := dao2.NewProductImgDaoByDB(productDao.DB)
		tmp, _ = file.Open()
		defer tmp.Close() // 关闭当前图片句柄避免资源泄漏
		// 上传图片
		if conf.UploadModel == consts.UploadModelLocal {
			path, err = util.UploadProductToLocalStatic(tmp, uId, service.Name+"_"+num)
		} else {
			path, err = util.UploadToQiNiu(tmp, file.Size)
		}
		if err != nil {
			code = e.ErrorUploadFile
			return serializer.Response{
				Status: code,
				Data:   e.GetMsg(code),
				Error:  path,
			}
		}
		// 构建商品图片模型
		productImg := &model2.ProductImg{
			ProductID: product.ID,
			ImgPath:   path,
		}
		// 保存商品图片到数据库
		err = productImgDao.CreateProductImg(productImg)
		if err != nil {
			code = e.ERROR
			return serializer.Response{
				Status: code,
				Msg:    e.GetMsg(code),
				Error:  err.Error(),
			}
		}
		wg.Done() // 完成一个图片处理，计数减1
	}

	wg.Wait() // 等待所有图片处理完成

	// 返回成功响应，包含创建的商品信息
	return serializer.Response{
		Status: code,
		Data:   serializer.BuildProduct(product),
		Msg:    e.GetMsg(code),
	}
}

// List 获取商品列表
// ctx: 上下文对象
// 返回值：serializer.Response 包含商品列表和总数的响应
func (service *ProductService) List(ctx context.Context) serializer.Response {
	var products []*model2.Product
	var total int64
	code := e.SUCCESS

	// 设置默认分页大小（15条/页）
	if service.PageSize == 0 {
		service.PageSize = 15
	}
	condition := make(map[string]interface{})
	if service.CategoryID != 0 {
		condition["category_id"] = service.CategoryID
	}
	// 初始化商品DAO
	productDao := dao2.NewProductDao(ctx)
	// 查询符合条件的商品总数
	total, err := productDao.CountProductByCondition(condition)
	if err != nil {
		code = e.ErrorDatabase
		return serializer.Response{
			Status: code,
			Msg:    e.GetMsg(code),
		}
	}
	// 并发查询商品列表（使用WaitGroup确保查询完成）
	wg := new(sync.WaitGroup)
	wg.Add(1)
	go func() {
		// 复用数据库连接
		productDao = dao2.NewProductDaoByDB(productDao.DB)
		// 按条件和分页查询商品
		products, _ = productDao.ListProductByCondition(condition, service.BasePage)
		wg.Done()
	}()
	wg.Wait()

	return serializer.BuildListResponse(serializer.BuildProducts(products), uint(total))
}

// 删除商品
// Delete 删除商品
// ctx: 上下文对象
// pId: 商品ID的字符串形式
// 返回值：serializer.Response 操作结果响应
func (service *ProductService) Delete(ctx context.Context, pId string) serializer.Response {
	code := e.SUCCESS

	productDao := dao2.NewProductDao(ctx)
	productId, _ := strconv.Atoi(pId)
	err := productDao.DeleteProduct(uint(productId))
	if err != nil {
		logging.Info(err)
		code = e.ErrorDatabase
		return serializer.Response{
			Status: code,
			Msg:    e.GetMsg(code),
			Error:  err.Error(),
		}
	}
	return serializer.Response{
		Status: code,
		Msg:    e.GetMsg(code),
	}
}

// 更新商品
func (service *ProductService) Update(ctx context.Context, pId string) serializer.Response {
	code := e.SUCCESS
	productDao := dao2.NewProductDao(ctx)

	productId, _ := strconv.Atoi(pId)
	product := &model2.Product{
		Name:          service.Name,
		CategoryID:    uint(service.CategoryID),
		Title:         service.Title,
		Info:          service.Info,
		ImgPath:       service.ImgPath,
		Price:         service.Price,
		DiscountPrice: service.DiscountPrice,
		OnSale:        service.OnSale,
	}
	err := productDao.UpdateProduct(uint(productId), product)
	if err != nil {
		logging.Info(err)
		code = e.ErrorDatabase
		return serializer.Response{
			Status: code,
			Msg:    e.GetMsg(code),
			Error:  err.Error(),
		}
	}
	return serializer.Response{
		Status: code,
		Msg:    e.GetMsg(code),
	}
}

// 搜索商品
func (service *ProductService) Search(ctx context.Context) serializer.Response {
	code := e.SUCCESS
	if service.PageSize == 0 {
		service.PageSize = 15
	}

	productDao := dao2.NewProductDao(ctx)
	products, err := productDao.SearchProduct(service.Info, service.BasePage)
	if err != nil {
		logging.Info(err)
		code = e.ErrorDatabase
		return serializer.Response{
			Status: code,
			Msg:    e.GetMsg(code),
			Error:  err.Error(),
		}
	}
	return serializer.BuildListResponse(serializer.BuildProducts(products), uint(len(products)))
}

// List 获取商品列表图片
func (service *ListProductImgService) List(ctx context.Context, pId string) serializer.Response {
	productImgDao := dao2.NewProductImgDao(ctx)
	productId, _ := strconv.Atoi(pId)
	productImgs, _ := productImgDao.ListProductImgByProductId(uint(productId))
	return serializer.BuildListResponse(serializer.BuildProductImgs(productImgs), uint(len(productImgs)))
}
