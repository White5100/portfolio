-- Separate databases per service. One Postgres instance is enough for a
-- two-day hackathon; production can split instances without changing URLs.
create database routeproof_routes;
create database routeproof_simulator;
create database routeproof_checker;
