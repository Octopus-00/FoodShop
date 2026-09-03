
ALTER TABLE stock_movements
    DROP CONSTRAINT fk_stock_movement_product;

ALTER TABLE stock_movements
    ALTER COLUMN product_id DROP NOT NULL;

ALTER TABLE stock_movements
    ADD COLUMN product_reference VARCHAR(50);

ALTER TABLE stock_movements
    ADD COLUMN product_name VARCHAR(255);

ALTER TABLE stock_movements
    ADD CONSTRAINT fk_stock_movement_product
        FOREIGN KEY (product_id)
        REFERENCES products(id)
        ON DELETE SET NULL;

