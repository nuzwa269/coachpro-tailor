package store

import "database/sql"

// DefaultSettings are the values a fresh shop starts with. Every one of
// them can be changed later from the Setup wizard or the Settings screen.
var DefaultSettings = map[string]string{
	"language":            "ur",
	"shop_name_ur":        "",
	"shop_name_en":        "",
	"address":             "",
	"phone":               "",
	"whatsapp":            "",
	"receipt_footer":      "",
	"logo":                "",
	"currency":            "Rs",
	"decimals":            "0",
	"date_format":         "dd-mm-yyyy",
	"receipt_lang":        "ur",
	"receipt_show_logo":   "1",
	"receipt_urdu_digits": "0",
	"receipt_start":       "1001",
	"delivery_days":       "7",
	"backup_dir":          "",
	"backup_hours":        "24",
	"backup_keep":         "30",
	"last_backup":         "",
	"setup_done":          "0",
	"country_code":        "92",
	"idle_minutes":        "15",
	"nastaliq_titles":     "1",
	"ready_msg_ur":        "السلام علیکم {name}، آپ کا آرڈر نمبر {order} تیار ہے۔ بقایا رقم: {balance}۔ {shop}",
	"ready_msg_en":        "Hello {name}, your order no. {order} is ready. Balance due: {balance}. {shop}",
}

type seedField struct{ ur, en string }
type seedOpt struct {
	gur, gen, ur, en string
	price            float64
}
type seedGarment struct {
	ur, en string
	rate   float64
	days   int
	fields []seedField
	opts   []seedOpt
}

var kameezFields = []seedField{
	{"لمبائی", "Length"}, {"تیرا", "Shoulder"}, {"بازو", "Sleeve"}, {"گلا", "Neck"},
	{"چھاتی", "Chest"}, {"کمر", "Waist"}, {"گھیرا", "Hem width"},
}
var shalwarFields = []seedField{{"شلوار لمبائی", "Shalwar length"}, {"پائنچہ", "Bottom"}}
var trouserFields = []seedField{{"لمبائی", "Length"}, {"کمر", "Waist"}, {"ہپ", "Hip"}, {"ران", "Thigh"}, {"پائنچہ", "Bottom"}}
var coatFields = []seedField{{"لمبائی", "Length"}, {"تیرا", "Shoulder"}, {"بازو", "Sleeve"}, {"چھاتی", "Chest"}, {"کمر", "Waist"}, {"ہپ", "Hip"}}

func concat(a ...[]seedField) []seedField {
	var out []seedField
	for _, x := range a {
		out = append(out, x...)
	}
	return out
}

var collarOpts = []seedOpt{
	{"کالر", "Collar", "بین", "Band", 0},
	{"کالر", "Collar", "کالر", "Shirt collar", 0},
	{"کالر", "Collar", "شیروانی کالر", "Sherwani collar", 100},
}
var cuffOpts = []seedOpt{{"کف", "Cuff", "سادہ بازو", "Plain sleeve", 0}, {"کف", "Cuff", "کف", "Cuff", 50}}
var pocketOpts = []seedOpt{
	{"جیب", "Pocket", "سامنے کی جیب", "Front pocket", 0},
	{"جیب", "Pocket", "سائیڈ جیبیں", "Side pockets", 0},
	{"جیب", "Pocket", "سامنے اور سائیڈ", "Front and side", 50},
}
var buttonOpts = []seedOpt{{"بٹن", "Buttons", "سادہ بٹن", "Plain buttons", 0}, {"بٹن", "Buttons", "فینسی بٹن", "Fancy buttons", 150}}
var embOpts = []seedOpt{{"کڑھائی", "Embroidery", "گلے پر کڑھائی", "Neck embroidery", 500}}

func opts(a ...[]seedOpt) []seedOpt {
	var out []seedOpt
	for _, x := range a {
		out = append(out, x...)
	}
	return out
}

var defaultGarments = []seedGarment{
	{"شلوار قمیض", "Shalwar Kameez", 1500, 7, concat(kameezFields, shalwarFields), opts(collarOpts, cuffOpts, pocketOpts, buttonOpts, embOpts)},
	{"کرتا", "Kurta", 1000, 7, kameezFields, opts(collarOpts, cuffOpts, pocketOpts, buttonOpts, embOpts)},
	{"واسکٹ", "Waistcoat", 1800, 7, []seedField{{"لمبائی", "Length"}, {"تیرا", "Shoulder"}, {"چھاتی", "Chest"}, {"کمر", "Waist"}, {"گلا", "Neck"}}, buttonOpts},
	{"شیروانی", "Sherwani", 8000, 14, concat(coatFields, []seedField{{"گلا", "Neck"}}), opts(buttonOpts, embOpts)},
	{"پینٹ کوٹ", "Pant Coat", 6000, 14, concat(coatFields, []seedField{{"پینٹ لمبائی", "Trouser length"}, {"پینٹ کمر", "Trouser waist"}, {"پائنچہ", "Bottom"}}), buttonOpts},
	{"پینٹ", "Trouser", 800, 5, trouserFields, nil},
	{"شرٹ", "Shirt", 900, 5, []seedField{{"لمبائی", "Length"}, {"تیرا", "Shoulder"}, {"بازو", "Sleeve"}, {"گلا", "Neck"}, {"چھاتی", "Chest"}, {"کمر", "Waist"}}, opts(cuffOpts, pocketOpts)},
	{"لیڈیز سوٹ", "Ladies Suit", 1500, 7, concat(kameezFields, []seedField{{"شلوار لمبائی", "Shalwar length"}, {"پائنچہ", "Bottom"}}), nil},
	{"بلاؤز", "Blouse", 800, 5, []seedField{{"لمبائی", "Length"}, {"تیرا", "Shoulder"}, {"بازو", "Sleeve"}, {"چھاتی", "Chest"}, {"کمر", "Waist"}}, nil},
}

var defaultStages = []struct {
	ur, en string
	final  bool
}{{"موصول", "Received", false}, {"کٹائی", "Cutting", false}, {"سلائی", "Stitching", false}, {"تیار", "Ready", true}}

var defaultExpenseCats = []seedField{
	{"کرایہ", "Rent"}, {"بجلی", "Electricity"}, {"دھاگہ بٹن", "Thread and buttons"},
	{"تنخواہ", "Salary"}, {"چائے پانی", "Tea and refreshments"}, {"دیگر", "Other"},
}

func seedDefaults(tx *sql.Tx, now string) error {
	for k, v := range DefaultSettings {
		if _, err := tx.Exec(`INSERT INTO settings(key,value) VALUES(?,?)`, k, v); err != nil {
			return err
		}
	}
	for i, g := range defaultGarments {
		res, err := tx.Exec(`INSERT INTO garment_types(name_ur,name_en,base_rate,default_days,sort_order,is_active,created_at,updated_at) VALUES(?,?,?,?,?,1,?,?)`,
			g.ur, g.en, g.rate, g.days, i+1, now, now)
		if err != nil {
			return err
		}
		gid, _ := res.LastInsertId()
		for j, f := range g.fields {
			if _, err := tx.Exec(`INSERT INTO measurement_fields(garment_type_id,name_ur,name_en,unit,sort_order,created_at,updated_at) VALUES(?,?,?,'in',?,?,?)`,
				gid, f.ur, f.en, j+1, now, now); err != nil {
				return err
			}
		}
		for j, o := range g.opts {
			if _, err := tx.Exec(`INSERT INTO design_options(garment_type_id,group_ur,group_en,name_ur,name_en,extra_price,sort_order,created_at,updated_at) VALUES(?,?,?,?,?,?,?,?,?)`,
				gid, o.gur, o.gen, o.ur, o.en, o.price, j+1, now, now); err != nil {
				return err
			}
		}
	}
	for i, st := range defaultStages {
		if _, err := tx.Exec(`INSERT INTO order_stages(name_ur,name_en,sort_order,is_final,created_at,updated_at) VALUES(?,?,?,?,?,?)`,
			st.ur, st.en, i+1, b2i(st.final), now, now); err != nil {
			return err
		}
	}
	for i, c := range defaultExpenseCats {
		if _, err := tx.Exec(`INSERT INTO expense_categories(name_ur,name_en,sort_order,created_at,updated_at) VALUES(?,?,?,?,?)`,
			c.ur, c.en, i+1, now, now); err != nil {
			return err
		}
	}
	_, err := tx.Exec(`INSERT INTO license(id,created_at,updated_at) VALUES(1,?,?)`, now, now)
	return err
}
