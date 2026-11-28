package functions

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"payment_service/api"
	"payment_service/structs/requests"
	"payment_service/structs/responses"

	beego "github.com/beego/beego/v2/server/web"

	gctrace "github.com/msys/go-common/trace"
)

// log returns the context-aware, structured logger for the payment service.
func log(ctx context.Context) *slog.Logger { return gctrace.Logger(ctx, "payment_service") }

func HubtelRequestViaMobileMoney(ctx context.Context, c *beego.Controller, req requests.HubtelMomoPaymentRequestDTO) (responses.HubtelPaymentRequestApiResponseDTO, error) {
	host, _ := beego.AppConfig.String("hubtelReceiveBaseUrl")
	salesId := req.ClientId
	authorizationKey := req.AuthKey

	// serviceId, _ := helpers.GetServiceId(req.Network)

	request := api.NewRequest(
		host,
		"/"+salesId+"/receive/mobilemoney",
		api.POST)
	request.HeaderField["Authorization"] = "Basic " + authorizationKey
	request.InterfaceParams["CustomerName"] = req.CustomerName
	request.InterfaceParams["Amount"] = req.Amount
	request.InterfaceParams["PrimaryCallbackUrl"] = req.PrimaryCallbackUrl
	request.InterfaceParams["ClientReference"] = req.ClientReference
	request.InterfaceParams["CustomerMsisdn"] = req.CustomerMsisdn
	request.InterfaceParams["CustomerEmail"] = req.CustomerEmail
	request.InterfaceParams["Channel"] = req.Channel
	request.InterfaceParams["Description"] = req.Description

	// request.Params = {"UserId": strconv.Itoa(int(userid))}
	client := api.Client{
		Request: request,
		Type_:   "body",
	}
	res, err := client.SendRequest(ctx)
	if err != nil {
		log(ctx).Error("hubtel request failed")
		c.Data["json"] = err.Error()
		return responses.HubtelPaymentRequestApiResponseDTO{}, err
	}
	defer res.Body.Close()
	read, err := io.ReadAll(res.Body)
	if err != nil {
		c.Data["json"] = err.Error()
	}

	// data := map[string]interface{}{}
	// var dataOri responses.UserOriResponseDTO
	var data responses.HubtelPaymentRequestApiResponseDTO
	json.Unmarshal(read, &data)
	c.Data["json"] = data

	log(ctx).Info("hubtel request completed")

	return data, nil
}

func HubtelSendMoneyViaMobileMoney(ctx context.Context, c *beego.Controller, req requests.HubtelMomoPaymentRequestDTO) (responses.HubtelSendPaymentApiResponseDTO, error) {
	host, _ := beego.AppConfig.String("hubtelSendBaseUrl")
	prepaidId := req.ClientId
	authorizationKey := req.AuthKey

	// serviceId, _ := helpers.GetServiceId(req.Network)

	request := api.NewRequest(
		host,
		"/"+prepaidId+"/send/mobilemoney",
		api.POST)
	request.HeaderField["Authorization"] = "Basic " + authorizationKey
	request.InterfaceParams["RecipientName"] = req.CustomerName
	request.InterfaceParams["Amount"] = req.Amount
	request.InterfaceParams["PrimaryCallbackUrl"] = req.PrimaryCallbackUrl
	request.InterfaceParams["ClientReference"] = req.ClientReference
	request.InterfaceParams["RecipientMsisdn"] = req.CustomerMsisdn
	request.InterfaceParams["CustomerEmail"] = req.CustomerEmail
	request.InterfaceParams["Channel"] = req.Channel
	request.InterfaceParams["Description"] = req.Description

	// request.Params = {"UserId": strconv.Itoa(int(userid))}
	client := api.Client{
		Request: request,
		Type_:   "body",
	}
	res, err := client.SendRequest(ctx)
	if err != nil {
		log(ctx).Error("hubtel send money failed")
		c.Data["json"] = err.Error()
		return responses.HubtelSendPaymentApiResponseDTO{}, err
	}
	defer res.Body.Close()
	read, err := io.ReadAll(res.Body)
	if err != nil {
		c.Data["json"] = err.Error()
	}

	// data := map[string]interface{}{}
	// var dataOri responses.UserOriResponseDTO
	var data responses.HubtelSendPaymentApiResponseDTO
	json.Unmarshal(read, &data)
	c.Data["json"] = data

	log(ctx).Info("hubtel send money completed")

	return data, nil
}

func HubtelNameInquiry(ctx context.Context, c *beego.Controller, mobileNumber string, channel string) (responses.HubtelNameInquiryApiResponseDTO, error) {
	host, _ := beego.AppConfig.String("hubtelNameInquiryBaseUrl")
	salesId, _ := beego.AppConfig.String("hubtelSalesID")
	authorizationKey, _ := beego.AppConfig.String("authorizationKeySales")

	// serviceId, _ := helpers.GetServiceId(req.Network)

	request := api.NewRequest(
		host,
		"/"+salesId+"/mobilemoney/verify?channel="+channel+"&customerMsisdn="+mobileNumber,
		api.GET)
	request.HeaderField["Authorization"] = "Basic " + authorizationKey

	// request.Params = {"UserId": strconv.Itoa(int(userid))}
	client := api.Client{
		Request: request,
		Type_:   "params",
	}
	res, err := client.SendRequest(ctx)
	if err != nil {
		log(ctx).Error("hubtel name inquiry failed")
		c.Data["json"] = err.Error()
		return responses.HubtelNameInquiryApiResponseDTO{}, err
	}
	defer res.Body.Close()
	read, err := io.ReadAll(res.Body)
	if err != nil {
		c.Data["json"] = err.Error()
	}

	// data := map[string]interface{}{}
	// var dataOri responses.UserOriResponseDTO
	var data responses.HubtelNameInquiryApiResponseDTO
	json.Unmarshal(read, &data)
	c.Data["json"] = data

	log(ctx).Info("hubtel name inquiry completed")

	return data, nil
}
