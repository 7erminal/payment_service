package controllers

import (
	"encoding/json"
	"errors"
	"payment_service/models"
	"payment_service/structs/requests"
	"payment_service/structs/responses"
	"strconv"
	"strings"

	beego "github.com/beego/beego/v2/server/web"
)

// OperatorController operations for Operator
type OperatorController struct {
	beego.Controller
}

// URLMapping ...
func (c *OperatorController) URLMapping() {
	c.Mapping("Post", c.Post)
	c.Mapping("GetOne", c.GetOne)
	c.Mapping("GetAll", c.GetAll)
	c.Mapping("Put", c.Put)
	c.Mapping("Delete", c.Delete)
}

// Post ...
// @Title Post
// @Description create Operator
// @Param	body		body 	requests.OperatorRequest	true		"body for Operator content"
// @Success 201 {int} responses.OperatorResponse
// @Failure 403 body is empty
// @router / [post]
func (c *OperatorController) Post() {
	var v requests.OperatorRequest
	json.Unmarshal(c.Ctx.Input.RequestBody, &v)

	statusCode := 400
	statusMessage := "Bad Request"
	result := &responses.OperatorResponse{}

	operator := models.Operator{
		OperatorName: v.OperatorName,
		OperatorCode: v.OperatorCode,
		Description:  v.Description,
	}

	if _, err := models.AddOperator(&operator); err == nil {
		c.Ctx.Output.SetStatus(200)
		result.OperatorId = strconv.FormatInt(operator.OperatorId, 10)
		result.OperatorName = operator.OperatorName
		result.OperatorCode = operator.OperatorCode
		result.Description = operator.Description
		result.Active = operator.Active
		statusCode = 200
		statusMessage = "Created"
		c.Data["json"] = responses.OperatorResponseDTO{
			StatusCode: statusCode,
			Result:     result,
			StatusDesc: statusMessage,
		}
	} else {
		c.Data["json"] = responses.OperatorResponseDTO{
			StatusCode: statusCode,
			Result:     result,
			StatusDesc: err.Error(),
		}
	}
	c.ServeJSON()
}

// GetOne ...
// @Title Get One
// @Description get Operator by id
// @Param	id		path 	string	true		"The key for staticblock"
// @Success 200 {object} responses.OperatorResponse
// @Failure 403 :id is empty
// @router /:id [get]
func (c *OperatorController) GetOne() {
	idStr := c.Ctx.Input.Param(":id")
	id, _ := strconv.ParseInt(idStr, 0, 64)
	v, err := models.GetOperatorById(id)
	if err != nil {
		c.Data["json"] = responses.OperatorResponseDTO{
			StatusCode: 400,
			Result:     &responses.OperatorResponse{},
			StatusDesc: err.Error(),
		}
	} else {
		result := &responses.OperatorResponse{
			OperatorId:   strconv.FormatInt(v.OperatorId, 10),
			OperatorName: v.OperatorName,
			OperatorCode: v.OperatorCode,
			Description:  v.Description,
			Active:       v.Active,
		}
		c.Data["json"] = responses.OperatorResponseDTO{
			StatusCode: 200,
			Result:     result,
			StatusDesc: "OK",
		}
	}
	c.ServeJSON()
}

// GetAll ...
// @Title Get All
// @Description get Operator
// @Param	query	query	string	false	"Filter. e.g. col1:v1,col2:v2 ..."
// @Param	fields	query	string	false	"Fields returned. e.g. col1,col2 ..."
// @Param	sortby	query	string	false	"Sorted-by fields. e.g. col1,col2 ..."
// @Param	order	query	string	false	"Order corresponding to each sortby field, if single value, apply to all sortby fields. e.g. desc,asc ..."
// @Param	limit	query	string	false	"Limit the size of result set. Must be an integer"
// @Param	offset	query	string	false	"Start position of result set. Must be an integer"
// @Success 200 {object} responses.OperatorResponseDTO
// @Failure 403
// @router / [get]
func (c *OperatorController) GetAll() {
	var fields []string
	var sortby []string
	var order []string
	var query = make(map[string]string)
	var limit int64 = 10
	var offset int64

	// fields: col1,col2,entity.col3
	if v := c.GetString("fields"); v != "" {
		fields = strings.Split(v, ",")
	}
	// limit: 10 (default is 10)
	if v, err := c.GetInt64("limit"); err == nil {
		limit = v
	}
	// offset: 0 (default is 0)
	if v, err := c.GetInt64("offset"); err == nil {
		offset = v
	}
	// sortby: col1,col2
	if v := c.GetString("sortby"); v != "" {
		sortby = strings.Split(v, ",")
	}
	// order: desc,asc
	if v := c.GetString("order"); v != "" {
		order = strings.Split(v, ",")
	}
	// query: k:v,k:v
	if v := c.GetString("query"); v != "" {
		for _, cond := range strings.Split(v, ",") {
			kv := strings.SplitN(cond, ":", 2)
			if len(kv) != 2 {
				c.Data["json"] = errors.New("Error: invalid query key/value pair")
				c.ServeJSON()
				return
			}
			k, v := kv[0], kv[1]
			query[k] = v
		}
	}

	l, err := models.GetAllOperator(query, fields, sortby, order, offset, limit)
	if err != nil {
		message := "Operators not found. " + err.Error()

		c.Data["json"] = responses.OperatorsResponseDTO{
			StatusCode: 404,
			Result:     &[]responses.OperatorResponse{},
			StatusDesc: message,
		}
	} else {
		operatorResp := []responses.OperatorResponse{}

		for _, opr := range l {
			m := opr.(models.Operator)

			operatorResp = append(operatorResp, responses.OperatorResponse{
				OperatorId:   strconv.FormatInt(m.OperatorId, 10),
				OperatorCode: m.OperatorCode,
				OperatorName: m.OperatorName,
				Description:  m.Description,
				Active:       m.Active,
			})
		}
		c.Data["json"] = responses.OperatorsResponseDTO{
			StatusCode: 200,
			Result:     &operatorResp,
			StatusDesc: "OK",
		}
	}
	c.ServeJSON()
}

// Put ...
// @Title Put
// @Description update the Operator
// @Param	id		path 	string	true		"The id you want to update"
// @Param	body		body 	requests.OperatorRequest	true		"body for Operator content"
// @Success 200 {object} responses.OperatorResponseDTO
// @Failure 403 :id is not int
// @router /:id [put]
func (c *OperatorController) Put() {
	idStr := c.Ctx.Input.Param(":id")
	id, _ := strconv.ParseInt(idStr, 0, 64)
	v := models.Operator{OperatorId: id}
	json.Unmarshal(c.Ctx.Input.RequestBody, &v)
	if err := models.UpdateOperatorById(&v); err == nil {
		c.Data["json"] = responses.OperatorResponseDTO{
			StatusCode: 200,
			Result: &responses.OperatorResponse{
				OperatorId:   strconv.FormatInt(v.OperatorId, 10),
				OperatorName: v.OperatorName,
				OperatorCode: v.OperatorCode,
				Description:  v.Description,
				Active:       v.Active,
			},
			StatusDesc: "OK",
		}
	} else {
		c.Data["json"] = err.Error()
	}
	c.ServeJSON()
}

// Delete ...
// @Title Delete
// @Description delete the Operator
// @Param	id		path 	string	true		"The id you want to delete"
// @Success 200 {string} delete success!
// @Failure 403 id is empty
// @router /:id [delete]
func (c *OperatorController) Delete() {
	idStr := c.Ctx.Input.Param(":id")
	id, _ := strconv.ParseInt(idStr, 0, 64)
	if err := models.DeleteOperator(id); err == nil {
		c.Data["json"] = "OK"
	} else {
		c.Data["json"] = err.Error()
	}
	c.ServeJSON()
}
