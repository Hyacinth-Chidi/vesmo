-- +goose Up
CREATE TABLE service_markups (
  product text PRIMARY KEY,
  markup_bp bigint NOT NULL
);
CREATE TABLE services (
  slug text PRIMARY KEY,
  name text NOT NULL,
  popular_rank int NULL
);
CREATE TABLE countries (
  slug text PRIMARY KEY,
  name text,
  iso text,
  prefix text
);
CREATE TABLE offers (
  country text NOT NULL,
  product text NOT NULL,
  operator text NOT NULL,
  cost_usd4 bigint NOT NULL,
  stock bigint NOT NULL,
  rate_bp int NULL,
  PRIMARY KEY (country, product, operator)
);
CREATE TABLE listings (
  product text NOT NULL,
  country text NOT NULL,
  credits bigint NOT NULL,
  max_cost_usd4 bigint NOT NULL,
  rate_bp int NULL,
  in_stock boolean NOT NULL,
  PRIMARY KEY (product, country)
);
CREATE INDEX listings_product_idx ON listings (product);

-- +goose Down
DROP TABLE listings;
DROP TABLE offers;
DROP TABLE countries;
DROP TABLE services;
DROP TABLE service_markups;
