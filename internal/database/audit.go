package database

import (
	"easywms-demo-v3/internal/models"
	"gorm.io/gorm"
)

// Triggers see the actual persisted values, including CSV updates and changes
// spread across nested stock transactions. Only requests with an audit ID opt in.
func InstallAudit(db *gorm.DB) error {
	return db.Transaction(func(tx *gorm.DB) error {
		if err := tx.AutoMigrate(&models.AuditChange{}); err != nil {
			return err
		}
		if err := tx.Exec(`CREATE OR REPLACE FUNCTION easywms_capture_change() RETURNS trigger LANGUAGE plpgsql AS $$
 DECLARE
 event_id bigint:=NULLIF(current_setting('easywms.audit_id',true),'')::bigint;
 excluded text[]:=ARRAY['password_hash','session_version','updated_at','logo','phone','address','email'];
 previous jsonb;
 current_row jsonb;
 BEGIN
 IF event_id IS NULL THEN RETURN NULL; END IF;
 IF TG_OP <> 'INSERT' THEN previous:=to_jsonb(OLD)-excluded; END IF;
 IF TG_OP <> 'DELETE' THEN current_row:=to_jsonb(NEW)-excluded; END IF;
 IF TG_OP='UPDATE' AND previous=current_row THEN RETURN NULL; END IF;
 INSERT INTO audit_changes(entry_id,resource,operation,old_data,new_data)
 VALUES(event_id,TG_TABLE_NAME,TG_OP,previous,current_row);
 RETURN NULL;
 END $$`).Error; err != nil {
			return err
		}
		for _, table := range []string{"products", "product_receive_units", "employees", "warehouses", "zones", "locations", "units", "product_categories", "storage_types", "suppliers", "customers", "reason_codes", "companies", "inventories", "inventory_lots", "stock_movements", "stock_counts", "adjustments"} {
			if !tx.Migrator().HasTable(table) {
				continue
			}
			if err := tx.Exec("CREATE OR REPLACE TRIGGER easywms_change AFTER INSERT OR UPDATE OR DELETE ON " + table + " FOR EACH ROW EXECUTE FUNCTION easywms_capture_change()").Error; err != nil {
				return err
			}
		}
		return nil
	})
}
