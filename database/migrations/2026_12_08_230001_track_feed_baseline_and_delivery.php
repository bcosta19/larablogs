<?php

use Illuminate\Database\Migrations\Migration;
use Illuminate\Database\Schema\Blueprint;
use Illuminate\Support\Facades\DB;
use Illuminate\Support\Facades\Schema;

return new class extends Migration
{
    public function up(): void
    {
        Schema::table('blogs', function (Blueprint $table): void {
            $table->timestamp('baselined_at')->nullable();
            $table->string('locale', 5)->default('pt-BR');
            $table->unique(['feed_url', 'notify_email']);
        });
        DB::table('blogs')->update(['baselined_at' => DB::raw('created_at')]);

        Schema::table('blog_posts', function (Blueprint $table): void {
            $table->text('notification_error')->nullable();
        });
    }

    public function down(): void
    {
        Schema::table('blog_posts', function (Blueprint $table): void {
            $table->dropColumn('notification_error');
        });
        Schema::table('blogs', function (Blueprint $table): void {
            $table->dropUnique(['feed_url', 'notify_email']);
            $table->dropColumn(['baselined_at', 'locale']);
        });
    }
};
