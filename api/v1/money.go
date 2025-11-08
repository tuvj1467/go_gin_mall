package v1

import (
	"go_gin_mall/consts"
	util "go_gin_mall/pkg/utils"
	"go_gin_mall/service"

	"github.com/gin-gonic/gin"
)

func ShowMoney(c *gin.Context) {
	showMoneyService := service.ShowMoneyService{}
	claim, _ := util.ParseToken(c.GetHeader("Authorization"))
	if err := c.ShouldBind(&showMoneyService); err == nil {
		res := showMoneyService.Show(c.Request.Context(), claim.ID)
		c.JSON(consts.StatusOK, res)
	} else {
		c.JSON(consts.IlleageRequest, err)
		util.LogrusObj.Infoln(err)
	}
}
