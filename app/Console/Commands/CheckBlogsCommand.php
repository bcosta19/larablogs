<?php

namespace App\Console\Commands;

use App\Models\Blog;
use App\Services\FeedException;
use App\Services\FeedService;
use Exception;
use Illuminate\Console\Command;

class CheckBlogsCommand extends Command
{
    /**
     * The name and signature of the console command.
     *
     * @var string
     */
    protected $signature = 'blogs:check {--blog= : ID do blog específico para verificar}';

    /**
     * The console command description.
     *
     * @var string
     */
    protected $description = 'Verifica os feeds dos blogs cadastrados e envia notificações de novas publicações';

    /**
     * Execute the console command.
     */
    public function handle(FeedService $feedService): int
    {
        $blogId = $this->option('blog');

        $query = Blog::query();
        if ($blogId) {
            $query->where('id', $blogId);
        } else {
            $query->where('is_active', true);
        }

        $blogs = $query->get();

        if ($blogs->isEmpty()) {
            $this->info('Nenhum blog ativo encontrado para verificar.');

            return self::SUCCESS;
        }

        $this->info("Iniciando verificação de {$blogs->count()} blog(s)...");

        $totalNew = 0;
        $failed = 0;

        foreach ($blogs as $blog) {
            $this->line("→ Verificando blog #{$blog->id}...");
            try {
                $newCount = $feedService->checkBlog($blog);
                $totalNew += $newCount;

                if ($newCount > 0) {
                    $this->info("  ✓ {$newCount} novo(s) artigo(s).");
                } else {
                    $this->comment('  • Nenhum artigo novo. Feed em dia.');
                }
            } catch (Exception $e) {
                $failed++;
                $reason = $e instanceof FeedException ? $e->getMessage() : $e::class;
                $this->error("  ✗ Falha no blog #{$blog->id}: {$reason}");
            }
        }

        $this->newLine();
        $this->info("Verificação concluída! Novos artigos: {$totalNew}; falhas: {$failed}.");

        return $failed === 0 ? self::SUCCESS : self::FAILURE;
    }
}
