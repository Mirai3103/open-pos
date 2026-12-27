-- Benchmark history ending today. The benchmark replaces :days before running it.
BEGIN;
SET LOCAL session_replication_role = replica;
SELECT setseed(0.42);
TRUNCATE inventory_consumption_lines, inventory_consumptions, inventory_batch_production_lines, inventory_batch_productions,
  inventory_ingredient_costs, inventory_stock_receipt_lines, inventory_stock_receipts, inventory_stock_adjustments, inventory_recipe_lines, inventory_recipes, inventory_ingredient_units, inventory_ingredients CASCADE;
CREATE TEMP TABLE ing ON COMMIT DROP AS SELECT n, uuidv7() AS id, CASE WHEN n <= 8 THEN 'PREPARED' ELSE 'RAW' END AS kind FROM generate_series(1,83) n;
INSERT INTO inventory_ingredients (id,name,kind,stock_unit_code,created_at) SELECT id,'Bench '||n,kind,'g',now()-make_interval(days=>:days) FROM ing;
CREATE TEMP TABLE t ON COMMIT DROP AS SELECT date_trunc('day', now() AT TIME ZONE 'Asia/Ho_Chi_Minh') AT TIME ZONE 'Asia/Ho_Chi_Minh' - make_interval(days=>:days) AS start;
-- receipts: opening one with every raw ingredient, then one a day with 8 lines
CREATE TEMP TABLE rc ON COMMIT DROP AS SELECT d, uuidv7() AS id, (SELECT start FROM t) + make_interval(days=>d, hours=>6) AS at, d>0 AND random()<0.03 AS v FROM generate_series(0,:days-1) d;
INSERT INTO inventory_stock_receipts (id,occurred_at,actor_staff_identity_id,recorded_at,voided_at,voided_by_staff_identity_id,void_reason)
 SELECT id,at,uuidv7(),at+ CASE WHEN d%10=0 THEN interval '2 days' ELSE interval '0' END, CASE WHEN v THEN at+interval '3 days' END, CASE WHEN v THEN uuidv7() END, CASE WHEN v THEN 'bench' END FROM rc;
WITH l AS (INSERT INTO inventory_stock_receipt_lines (receipt_id,ingredient_id,quantity,unit_code,stock_quantity,amount_vnd,position)
 SELECT rc.id,i.id,10000,'g',10000+round((random()*999)::numeric,3),200000,i.n FROM rc JOIN ing i ON i.kind='RAW' AND (d=0 OR (i.n+d*8)%75<8) RETURNING id,ingredient_id,receipt_id)
INSERT INTO inventory_ingredient_costs (ingredient_id,amount_vnd,quantity,unit_code,cost_per_stock_unit,actor_staff_identity_id,receipt_line_id,recorded_at)
 SELECT l.ingredient_id,200000,10000,'g',20,uuidv7(),l.id,r.recorded_at FROM l JOIN rc ON rc.id=l.receipt_id JOIN LATERAL (SELECT rc.at AS recorded_at) r ON true;
-- productions
CREATE TEMP TABLE pr ON COMMIT DROP AS SELECT d,i.n,i.id AS ing,uuidv7() AS id,(SELECT start FROM t)+make_interval(days=>d,hours=>7,mins=>i.n) AS at, random()<0.02 AS v FROM generate_series(0,:days-1) d JOIN ing i ON kind='PREPARED';
INSERT INTO inventory_batch_productions (id,ingredient_id,batches,yield_stock_quantity,actor_staff_identity_id,recorded_at,voided_at,voided_by_staff_identity_id,void_reason)
 SELECT id,ing,1,2000,uuidv7(),at,CASE WHEN v THEN at END,CASE WHEN v THEN uuidv7() END,CASE WHEN v THEN 'bench' END FROM pr;
INSERT INTO inventory_batch_production_lines (production_id,ingredient_id,ingredient_name,stock_quantity)
 SELECT pr.id,i.id,'x',round((100+random()*50)::numeric,3) FROM pr JOIN ing i ON i.kind='RAW' AND (i.n+pr.n*9)%75<3;
-- counts of raw ingredients every 14 days, and small deltas
INSERT INTO inventory_stock_adjustments (ingredient_id,mode,quantity,unit_code,target_stock_quantity,stock_delta,reason,actor_staff_identity_id,recorded_at)
 SELECT id,'SET',5000,'g',5000,-10,'OPENING',uuidv7(),(SELECT start FROM t)+make_interval(days=>d,hours=>21,mins=>30,secs=>n) FROM ing JOIN generate_series(0,:days-1) d ON kind='RAW' AND (d+n)%14=0;
INSERT INTO inventory_stock_adjustments (ingredient_id,mode,quantity,unit_code,stock_delta,reason,actor_staff_identity_id,recorded_at)
 SELECT id,'DELTA',-20.5,'g',-20.5,'DAMAGED',uuidv7(),(SELECT start FROM t)+make_interval(days=>d,hours=>15,secs=>n) FROM ing JOIN generate_series(0,:days-1) d ON (d*5+n)%40=0;
-- sales: 240 units a day, 4 lines each
CREATE TEMP TABLE cs ON COMMIT DROP AS SELECT g,uuidv7() AS id,(SELECT start FROM t)+make_interval(days=>(g/240)::int,secs=>25200+random()*54000) AS at,random()<0.02 AS v FROM generate_series(0,:days*240-1) g ORDER BY 1;
INSERT INTO inventory_consumptions (id,preparation_unit_id,menu_item_id,status,cost_status,cost_total_vnd,recorded_at,voided_at)
 SELECT id,uuidv7(),uuidv7(),CASE WHEN v THEN 'VOIDED' ELSE 'ACTIVE' END,'COMPLETE',10000,at,CASE WHEN v THEN at END FROM cs;
INSERT INTO inventory_consumption_lines (consumption_id,ingredient_id,ingredient_name,ingredient_kind,stock_unit_code,quantity,cost_per_stock_unit,line_cost_vnd)
 SELECT cs.id,i.id,'x',i.kind,'g',round((5+random()*30)::numeric,3),20,100 FROM cs CROSS JOIN generate_series(0,3) k JOIN ing i ON i.n = CASE k WHEN 0 THEN 1+g%8 WHEN 1 THEN 9+(g*7)%25 WHEN 2 THEN 34+(g*11)%25 ELSE 59+(g*3)%25 END;
COMMIT;
