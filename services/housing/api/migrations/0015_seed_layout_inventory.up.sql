-- 0015_seed_layout_inventory.up.sql
-- Housing inventory for campus "rabat": the exact layout cmd/seed creates
-- (R1-R20), so a fresh database is usable without running the seed command.
--
--   R1-R4:  apartments (capacity 4), buildings A-H
--   R5-R8:  rooms, buildings A-H
--   R9-R20: rooms, buildings A-C
--   5 floors per building (0-4); 15 rooms or 4 apartments per floor
--   Common areas: one corridor per floor, kitchens on floors 0/2/4,
--   one laundry per residence (ground floor of the first building).
--
-- Idempotent: every insert is ON CONFLICT DO NOTHING, so running this on a
-- database already populated by cmd/seed is a no-op. Unit codes are derived
-- by trg_dorm_units_set_code (0003), exactly as for seed inserts.

DO $$
DECLARE
    v_campus_id   INT;
    r             RECORD;
    v_residence_id INT;
    v_building_id  INT;
    v_floor_id     INT;
    b             TEXT;
    f             INT;
    u             INT;
BEGIN
    SELECT id INTO v_campus_id FROM campuses WHERE code = 'rabat';
    IF v_campus_id IS NULL THEN
        RETURN; -- campuses are inserted by 0001; nothing to do if absent.
    END IF;

    FOR r IN
        SELECT * FROM (VALUES
            ('1',  'R1',  'male_only',   'apart', ARRAY['A','B','C','D','E','F','G','H']),
            ('2',  'R2',  'female_only', 'apart', ARRAY['A','B','C','D','E','F','G','H']),
            ('3',  'R3',  'male_only',   'apart', ARRAY['A','B','C','D','E','F','G','H']),
            ('4',  'R4',  'female_only', 'apart', ARRAY['A','B','C','D','E','F','G','H']),
            ('5',  'R5',  'female_only', 'room',  ARRAY['A','B','C','D','E','F','G','H']),
            ('6',  'R6',  'male_only',   'room',  ARRAY['A','B','C','D','E','F','G','H']),
            ('7',  'R7',  'female_only', 'room',  ARRAY['A','B','C','D','E','F','G','H']),
            ('8',  'R8',  'male_only',   'room',  ARRAY['A','B','C','D','E','F','G','H']),
            ('9',  'R9',  'male_only',   'room',  ARRAY['A','B','C']),
            ('10', 'R10', 'male_only',   'room',  ARRAY['A','B','C']),
            ('11', 'R11', 'female_only', 'room',  ARRAY['A','B','C']),
            ('12', 'R12', 'male_only',   'room',  ARRAY['A','B','C']),
            ('13', 'R13', 'female_only', 'room',  ARRAY['A','B','C']),
            ('14', 'R14', 'male_only',   'room',  ARRAY['A','B','C']),
            ('15', 'R15', 'female_only', 'room',  ARRAY['A','B','C']),
            ('16', 'R16', 'male_only',   'room',  ARRAY['A','B','C']),
            ('17', 'R17', 'female_only', 'room',  ARRAY['A','B','C']),
            ('18', 'R18', 'male_only',   'room',  ARRAY['A','B','C']),
            ('19', 'R19', 'female_only', 'room',  ARRAY['A','B','C']),
            ('20', 'R20', 'male_only',   'room',  ARRAY['A','B','C'])
        ) AS t(code, name, gender, layout, buildings)
    LOOP
        INSERT INTO residences (campus_id, code, name, gender_policy)
        VALUES (v_campus_id, r.code, r.name, r.gender::residence_gender_policy)
        ON CONFLICT (campus_id, code) DO NOTHING;

        SELECT id INTO v_residence_id
        FROM residences
        WHERE campus_id = v_campus_id AND code = r.code;

        FOREACH b IN ARRAY r.buildings LOOP
            INSERT INTO buildings (residence_id, code, name)
            VALUES (v_residence_id, b, 'Building ' || b)
            ON CONFLICT (residence_id, code) DO NOTHING;

            SELECT id INTO v_building_id
            FROM buildings
            WHERE residence_id = v_residence_id AND code = b;

            FOR f IN 0..4 LOOP
                INSERT INTO floors (building_id, floor_number)
                VALUES (v_building_id, f)
                ON CONFLICT (building_id, floor_number) DO NOTHING;

                SELECT id INTO v_floor_id
                FROM floors
                WHERE building_id = v_building_id AND floor_number = f;

                IF r.layout = 'apart' THEN
                    FOR u IN 1..4 LOOP
                        INSERT INTO dorm_units (floor_id, unit_number, unit_type, capacity)
                        VALUES (v_floor_id, u::text, 'apart', 4)
                        ON CONFLICT (floor_id, unit_number) DO NOTHING;
                    END LOOP;
                ELSE
                    FOR u IN 1..15 LOOP
                        INSERT INTO dorm_units (floor_id, unit_number, unit_type, capacity)
                        VALUES (v_floor_id, u::text, 'room', 1)
                        ON CONFLICT (floor_id, unit_number) DO NOTHING;
                    END LOOP;
                END IF;

                INSERT INTO dorm_units (floor_id, unit_number, unit_type, capacity)
                VALUES (v_floor_id, 'CORR', 'corridor', 0)
                ON CONFLICT (floor_id, unit_number) DO NOTHING;

                IF f IN (0, 2, 4) THEN
                    INSERT INTO dorm_units (floor_id, unit_number, unit_type, capacity)
                    VALUES (v_floor_id, 'KITCH', 'kitchen', 0)
                    ON CONFLICT (floor_id, unit_number) DO NOTHING;
                END IF;

                IF f = 0 AND b = r.buildings[1] THEN
                    INSERT INTO dorm_units (floor_id, unit_number, unit_type, capacity)
                    VALUES (v_floor_id, 'LAUND', 'laundry', 0)
                    ON CONFLICT (floor_id, unit_number) DO NOTHING;
                END IF;
            END LOOP;
        END LOOP;
    END LOOP;
END $$;
