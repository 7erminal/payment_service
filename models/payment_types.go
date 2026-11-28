package models

import (
	"errors"
	"github.com/beego/beego/v2/core/logs"
	"reflect"
	"strings"
	"time"

	"github.com/beego/beego/v2/client/orm"
)

type Payment_types struct {
	PaymentTypeId int64     `orm:"auto"`
	PaymentType   string    `orm:"size(255)"`
	Description   string    `orm:"size(255)"`
	DateCreated   time.Time `orm:"type(datetime)"`
	DateModified  time.Time `orm:"type(datetime)"`
	CreatedBy     string
	ModifiedBy    string
	Active        int
}

func init() {
	orm.RegisterModel(new(Payment_types))
}

// AddPayment_types insert a new Payment_types into database and returns
// last inserted Id on success.
func AddPayment_types(m *Payment_types) (id int64, err error) {
	o := orm.NewOrm()
	id, err = o.Insert(m)
	return
}

// GetPayment_typesById retrieves Payment_types by Id. Returns error if
// Id doesn't exist
func GetPayment_typesById(id int64) (v *Payment_types, err error) {
	o := orm.NewOrm()
	v = &Payment_types{PaymentTypeId: id}
	if err = o.QueryTable(new(Payment_types)).Filter("Id", id).RelatedSel().One(v); err == nil {
		return v, nil
	}
	return nil, err
}

// GetAllPayment_types retrieves all Payment_types matches certain condition. Returns empty list if
// no records exist
func GetAllPayment_types(query map[string]string, fields []string, sortby []string, order []string,
	offset int64, limit int64) (ml []interface{}, err error) {
	o := orm.NewOrm()
	qs := o.QueryTable(new(Payment_types))
	// query k=v
	for k, v := range query {
		// rewrite dot-notation to Object__Attribute
		k = strings.Replace(k, ".", "__", -1)
		qs = qs.Filter(k, v)
	}
	// order by:
	var sortFields []string
	if len(sortby) != 0 {
		if len(sortby) == len(order) {
			// 1) for each sort field, there is an associated order
			for i, v := range sortby {
				orderby := ""
				if order[i] == "desc" {
					orderby = "-" + v
				} else if order[i] == "asc" {
					orderby = v
				} else {
					return nil, errors.New("Error: Invalid order. Must be either [asc|desc]")
				}
				sortFields = append(sortFields, orderby)
			}
			qs = qs.OrderBy(sortFields...)
		} else if len(sortby) != len(order) && len(order) == 1 {
			// 2) there is exactly one order, all the sorted fields will be sorted by this order
			for _, v := range sortby {
				orderby := ""
				if order[0] == "desc" {
					orderby = "-" + v
				} else if order[0] == "asc" {
					orderby = v
				} else {
					return nil, errors.New("Error: Invalid order. Must be either [asc|desc]")
				}
				sortFields = append(sortFields, orderby)
			}
		} else if len(sortby) != len(order) && len(order) != 1 {
			return nil, errors.New("Error: 'sortby', 'order' sizes mismatch or 'order' size is not 1")
		}
	} else {
		if len(order) != 0 {
			return nil, errors.New("Error: unused 'order' fields")
		}
	}

	var l []Payment_types
	qs = qs.OrderBy(sortFields...).RelatedSel()
	if _, err = qs.Limit(limit, offset).All(&l, fields...); err == nil {
		if len(fields) == 0 {
			for _, v := range l {
				ml = append(ml, v)
			}
		} else {
			// trim unused fields
			for _, v := range l {
				m := make(map[string]interface{})
				val := reflect.ValueOf(v)
				for _, fname := range fields {
					m[fname] = val.FieldByName(fname).Interface()
				}
				ml = append(ml, m)
			}
		}
		return ml, nil
	}
	return nil, err
}

// UpdatePayment_types updates Payment_types by Id and returns error if
// the record to be updated doesn't exist
func UpdatePayment_typesById(m *Payment_types) (err error) {
	o := orm.NewOrm()
	v := Payment_types{PaymentTypeId: m.PaymentTypeId}
	// ascertain id exists in the database
	if err = o.Read(&v); err == nil {
		var num int64
		if num, err = o.Update(m); err == nil {
			logs.Info("Number of records updated in database:", num)
		}
	}
	return
}

// DeletePayment_types deletes Payment_types by Id and returns error if
// the record to be deleted doesn't exist
func DeletePayment_types(id int64) (err error) {
	o := orm.NewOrm()
	v := Payment_types{PaymentTypeId: id}
	// ascertain id exists in the database
	if err = o.Read(&v); err == nil {
		var num int64
		if num, err = o.Delete(&Payment_types{PaymentTypeId: id}); err == nil {
			logs.Info("Number of records deleted in database:", num)
		}
	}
	return
}
