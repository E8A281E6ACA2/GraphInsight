-- TEST-ONLY synthetic projection; never a production migration.
-- Derived from backend/admin/models.py:20-89 and the migrations bound in proposal.
-- Execute only as the separately authorized setup owner in an empty exclusive DB.
-- Fixed synthetic names; passwords are NOT here. H/owner provisions role secrets.
\set ON_ERROR_STOP on
BEGIN;
REVOKE ALL ON SCHEMA public FROM PUBLIC;
REVOKE CONNECT ON DATABASE :"DBNAME" FROM PUBLIC;
CREATE ROLE gi070_actor NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT NOBYPASSRLS;
CREATE ROLE gi070_observer NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT NOBYPASSRLS;
CREATE TABLE public.admin_users (
 id integer PRIMARY KEY,
 username varchar(50) UNIQUE NOT NULL,
 password_hash varchar(255) NOT NULL,
 email varchar(100) UNIQUE NOT NULL
);
CREATE TABLE public.admin_configs (
 id serial PRIMARY KEY,
 category varchar(50) NOT NULL,
 key varchar(100) NOT NULL,
 value text NOT NULL,
 description text,
 is_sensitive boolean DEFAULT false,
 is_encrypted boolean DEFAULT false,
 updated_by integer REFERENCES public.admin_users(id),
 updated_at timestamptz DEFAULT now(),
 version integer DEFAULT 1,
 CONSTRAINT uq_admin_config_category_key UNIQUE(category,key)
);
CREATE TABLE public.admin_logs (
 id serial PRIMARY KEY,
 user_id integer REFERENCES public.admin_users(id),
 operator_id integer REFERENCES public.admin_users(id),
 tenant_id varchar(100), project_id varchar(100), kb_id varchar(100), trace_id varchar(100),
 action varchar(100) NOT NULL, resource varchar(100), resource_id varchar(100),
 details text, ip_address varchar(50), user_agent varchar(500),
 status varchar(20) DEFAULT 'success', error_message text,
 created_at timestamptz DEFAULT now()
);
INSERT INTO public.admin_users(id,username,password_hash,email) VALUES
 (7,'synthetic_a','NOT_AN_AUTH_CREDENTIAL','a@example.invalid'),
 (8,'synthetic_b','NOT_AN_AUTH_CREDENTIAL','b@example.invalid');
INSERT INTO public.admin_configs(id,category,key,value,is_sensitive,is_encrypted,updated_by,updated_at,version) VALUES
 (101,'retrieval','mode','keyword',false,false,NULL,'2030-01-01T00:00:00Z',7),
 (102,'retrieval','rrf_k','60',false,false,NULL,'2030-01-01T00:00:00Z',1),
 (103,'system','fixture_marker','synthetic',false,false,NULL,'2030-01-01T00:00:00Z',1);
INSERT INTO public.admin_logs(id,action,resource,details,status,created_at)
 VALUES (900,'fixture_seed','fixture','{}','success','2030-01-01T00:00:00Z');
SELECT setval(pg_get_serial_sequence('public.admin_logs','id'),900,true);
SELECT setval(pg_get_serial_sequence('public.admin_configs','id'),103,true);
GRANT CONNECT ON DATABASE :"DBNAME" TO gi070_actor,gi070_observer;
GRANT USAGE ON SCHEMA public TO gi070_actor,gi070_observer;
GRANT SELECT(id,category,key,value,is_sensitive,is_encrypted,updated_by,updated_at,version)
 ON public.admin_configs TO gi070_actor,gi070_observer;
GRANT UPDATE(value,updated_by,updated_at,version) ON public.admin_configs TO gi070_actor;
GRANT INSERT(user_id,operator_id,tenant_id,trace_id,action,resource,resource_id,details,ip_address,user_agent,status)
 ON public.admin_logs TO gi070_actor;
GRANT USAGE ON SEQUENCE public.admin_logs_id_seq TO gi070_actor;
GRANT SELECT(id,user_id,operator_id,tenant_id,project_id,kb_id,trace_id,action,resource,resource_id,details,ip_address,user_agent,status,created_at)
 ON public.admin_logs TO gi070_observer;
COMMIT;
-- Owner must provision one login per role and exact inherited privileges or set
-- these fixture roles LOGIN with private secret provisioning before real use.
-- Roles above are deliberately NOLOGIN; merely applying this file cannot run T/O.
-- No default PUBLIC table/sequence privileges; no role owns any fixture object.
