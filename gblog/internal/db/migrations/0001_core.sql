-- Same tables and indexes the Laravel migrations create, for installs that never ran the PHP app.
-- Skipped when the Laravel schema is already present.
CREATE TABLE "users" ("id" integer primary key autoincrement not null, "name" varchar not null, "email" varchar not null, "email_verified_at" datetime, "password" varchar not null, "remember_token" varchar, "created_at" datetime, "updated_at" datetime, "is_owner" tinyint(1) not null default '0', "must_change_password" tinyint(1) not null default '0');
CREATE UNIQUE INDEX "users_email_unique" on "users" ("email");
CREATE TABLE "blogs" ("id" integer primary key autoincrement not null, "title" varchar not null, "url" varchar not null, "feed_url" varchar not null, "notify_email" varchar not null, "is_active" tinyint(1) not null default '1', "last_checked_at" datetime, "last_error" text, "created_at" datetime, "updated_at" datetime, "baselined_at" datetime, "locale" varchar not null default 'pt-BR');
CREATE UNIQUE INDEX "blogs_feed_url_notify_email_unique" on "blogs" ("feed_url", "notify_email");
CREATE TABLE "blog_posts" ("id" integer primary key autoincrement not null, "blog_id" integer not null, "guid" varchar not null, "title" varchar not null, "url" text not null, "published_at" datetime, "notified_at" datetime, "created_at" datetime, "updated_at" datetime, "notification_error" text, foreign key("blog_id") references "blogs"("id") on delete cascade);
CREATE UNIQUE INDEX "blog_posts_blog_id_guid_unique" on "blog_posts" ("blog_id", "guid");
CREATE TABLE "mail_settings" ("id" integer primary key autoincrement not null, "provider" varchar not null, "api_key" text not null, "from_address" varchar not null, "created_at" datetime, "updated_at" datetime);
CREATE TABLE "mail_test_results" ("id" varchar not null, "status" varchar not null, "created_at" datetime, "updated_at" datetime, primary key ("id"));
