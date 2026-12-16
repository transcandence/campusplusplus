-- 0015_seed_layout_inventory.down.sql
-- Removes the rabat inventory inserted by the up migration. Buildings,
-- floors and dorm units cascade from residences. Fails (by design) if
-- operational rows such as cleaning shifts still reference a residence.

DELETE FROM residences r
USING campuses c
WHERE r.campus_id = c.id
  AND c.code = 'rabat'
  AND r.code IN ('1','2','3','4','5','6','7','8','9','10',
                 '11','12','13','14','15','16','17','18','19','20');
