<?php

use App\Jobs\NotifyBlogPost;
use App\Models\Blog;
use App\Models\BlogPost;
use App\Models\User;
use App\Notifications\NewBlogPostNotification;
use App\Services\FeedService;
use App\Services\MailSettings;
use App\Services\PublicArticleUrl;
use Illuminate\Database\Schema\Blueprint;
use Illuminate\Support\Facades\DB;
use Illuminate\Support\Facades\Http;
use Illuminate\Support\Facades\Notification;
use Illuminate\Support\Facades\Schema;
use Inertia\Testing\AssertableInertia as Assert;

beforeEach(function () {
    $this->actingAs(User::factory()->create(['is_owner' => true]));
    Http::preventStrayRequests();
    $this->app->instance(PublicArticleUrl::class, new class extends PublicArticleUrl
    {
        public function resolve(string $url): array
        {
            if (parse_url($url, PHP_URL_HOST) === 'techblog.exemplo.com') {
                return ['host' => 'techblog.exemplo.com', 'port' => 443, 'addresses' => ['192.0.2.10']];
            }

            return parent::resolve($url);
        }
    });
});

$sampleRss = <<<'XML'
<?xml version="1.0" encoding="UTF-8"?>
<rss version="2.0">
  <channel>
    <title>Tech Blog Exemplo</title>
    <link>https://techblog.exemplo.com</link>
    <description>Artigos sobre tecnologia</description>
    <item>
      <title>Primeiro Artigo Incrível</title>
      <link>https://techblog.exemplo.com/posts/primeiro</link>
      <guid>guid-12345</guid>
      <pubDate>Sun, 25 Oct 2026 12:00:00 +0000</pubDate>
    </item>
  </channel>
</rss>
XML;

$sampleHtml = <<<'HTML'
<!DOCTYPE html>
<html>
  <head>
    <title>Meu Blog de Tecnologia</title>
    <link rel="alternate" type="application/rss+xml" title="Feed RSS" href="https://techblog.exemplo.com/feed.xml" />
  </head>
  <body><h1>Bem-vindo ao blog</h1></body>
</html>
HTML;

test('can view home page with inertia', function () {
    Blog::create([
        'title' => 'Blog de Teste',
        'url' => 'https://teste.com',
        'feed_url' => 'https://teste.com/feed',
        'notify_email' => 'dev@teste.com',
        'is_active' => true,
    ]);

    $response = $this->get(route('home'));

    $response->assertOk();
    $response->assertInertia(fn (Assert $page) => $page
        ->component('Welcome')
        ->has('blogs', 1)
        ->where('blogs.0.title', 'Blog de Teste')
        ->has('stats')
        ->where('stats.total_blogs', 1)
        ->where('stats.active_blogs', 1)
    );
});

test('can store blog discovering feed from html', function () use ($sampleHtml, $sampleRss) {
    Http::fake([
        'https://techblog.exemplo.com/' => Http::response($sampleHtml, 200, ['Content-Type' => 'text/html']),
        'https://techblog.exemplo.com/feed.xml' => Http::response($sampleRss, 200, ['Content-Type' => 'application/rss+xml']),
    ]);

    Notification::fake();

    $response = $this->post(route('blogs.store'), [
        'url' => 'https://techblog.exemplo.com',
        'notify_email' => 'leitor@exemplo.com',
        'title' => '',
    ]);

    $response->assertRedirect(route('home'));
    $response->assertSessionHas('success');

    $this->assertDatabaseHas('blogs', [
        'feed_url' => 'https://techblog.exemplo.com/feed.xml',
        'notify_email' => 'leitor@exemplo.com',
    ]);

    // Baseline não deve disparar notificação inicial
    Notification::assertNothingSent();

    // O post inicial deve ter sido salvo no banco como ponto de partida
    $this->assertDatabaseHas('blog_posts', [
        'guid' => 'guid-12345',
        'title' => 'Primeiro Artigo Incrível',
    ]);
});

test('repeated checks queue and deliver a new post only once', function () {
    Notification::fake();

    $blog = Blog::create([
        'title' => 'Tech Blog Exemplo',
        'url' => 'https://techblog.exemplo.com',
        'feed_url' => 'https://techblog.exemplo.com/feed.xml',
        'notify_email' => 'leitor@exemplo.com',
        'is_active' => true,
        'baselined_at' => now(),
    ]);

    // Já existe o post 1 arquivado
    BlogPost::create([
        'blog_id' => $blog->id,
        'guid' => 'guid-12345',
        'title' => 'Primeiro Artigo Incrível',
        'url' => 'https://techblog.exemplo.com/posts/primeiro',
        'published_at' => now()->subDay(),
        'notified_at' => now()->subDay(),
    ]);

    // Novo feed traz o post 2
    $updatedRss = <<<'XML'
    <?xml version="1.0" encoding="UTF-8"?>
    <rss version="2.0">
      <channel>
        <title>Tech Blog Exemplo</title>
        <link>https://techblog.exemplo.com</link>
        <item>
          <title>Primeiro Artigo Incrível</title>
          <link>https://techblog.exemplo.com/posts/primeiro</link>
          <guid>guid-12345</guid>
        </item>
        <item>
          <title>Segundo Artigo Fresquinho</title>
          <link>https://techblog.exemplo.com/posts/segundo</link>
          <guid>guid-67890</guid>
          <pubDate>Mon, 26 Oct 2026 01:00:00 -0300</pubDate>
        </item>
      </channel>
    </rss>
    XML;

    Http::fake([
        'https://techblog.exemplo.com/feed.xml' => Http::response($updatedRss, 200, ['Content-Type' => 'application/rss+xml']),
    ]);

    $response = $this->post(route('blogs.check', $blog));

    $response->assertRedirect();
    $response->assertSessionHas('success');

    $this->assertDatabaseHas('blog_posts', [
        'blog_id' => $blog->id,
        'guid' => 'guid-67890',
        'title' => 'Segundo Artigo Fresquinho',
        'published_at' => '2026-10-26 04:00:00',
    ]);

    $this->post(route('blogs.check', $blog))->assertSessionHas('info');
    expect(DB::table('jobs')->count())->toBe(1);
    Notification::assertNothingSent();
    $this->artisan('queue:work', ['connection' => 'database', '--once' => true, '--sleep' => 0])->assertSuccessful();

    Notification::assertSentOnDemand(
        NewBlogPostNotification::class,
        function ($notification, $channels, $notifiable) use ($blog) {
            return $notifiable->routes['mail'] === $blog->notify_email &&
                   $notification->post->guid === 'guid-67890';
        }
    );
    expect(BlogPost::where('guid', 'guid-67890')->firstOrFail()->notified_at)->not->toBeNull();
});

test('a truncated legacy ID shared by several items stays with the article it was archived for', function () {
    Notification::fake();
    $blog = Blog::create([
        'title' => 'Tech Blog Exemplo', 'url' => 'https://techblog.exemplo.com', 'feed_url' => 'https://techblog.exemplo.com/feed.xml',
        'notify_email' => 'leitor@exemplo.com', 'is_active' => true, 'baselined_at' => now(),
    ]);
    $prefix = str_repeat('x', 250);
    $archived = BlogPost::create([
        'blog_id' => $blog->id, 'guid' => $prefix, 'title' => 'Second', 'url' => 'https://techblog.exemplo.com/second', 'notified_at' => now()->subDay(),
    ]);
    $feed = <<<XML
    <rss version="2.0"><channel><title>Tech Blog Exemplo</title>
      <item><title>First</title><link>https://techblog.exemplo.com/first</link><guid>{$prefix}a</guid></item>
      <item><title>Second</title><link>https://techblog.exemplo.com/second</link><guid>{$prefix}b</guid></item>
    </channel></rss>
    XML;
    Http::fake(['https://techblog.exemplo.com/feed.xml' => Http::response($feed, 200, ['Content-Type' => 'application/rss+xml'])]);

    expect(app(FeedService::class)->checkBlog($blog))->toBe(1)
        ->and($archived->fresh()->guid)->toBe('sha256:'.hash('sha256', "{$prefix}b"))
        ->and($archived->fresh()->notified_at)->not->toBeNull()
        ->and(BlogPost::where('guid', 'sha256:'.hash('sha256', "{$prefix}a"))->firstOrFail()->url)->toBe('https://techblog.exemplo.com/first');
});

test('a queue on another database connection is refused before anything is recorded', function () use ($sampleRss) {
    config([
        'database.connections.other' => ['driver' => 'sqlite', 'database' => ':memory:', 'prefix' => ''],
        'queue.connections.database.connection' => 'other',
    ]);
    Schema::connection('other')->create('jobs', function (Blueprint $table) {
        $table->id();
        $table->string('queue')->index();
        $table->longText('payload');
        $table->unsignedTinyInteger('attempts');
        $table->unsignedInteger('reserved_at')->nullable();
        $table->unsignedInteger('available_at');
        $table->unsignedInteger('created_at');
    });
    $blog = Blog::create([
        'title' => 'Tech Blog Exemplo', 'url' => 'https://techblog.exemplo.com', 'feed_url' => 'https://techblog.exemplo.com/feed.xml',
        'notify_email' => 'leitor@exemplo.com', 'is_active' => true, 'baselined_at' => now(),
    ]);
    Http::fake(['https://techblog.exemplo.com/feed.xml' => Http::response($sampleRss, 200, ['Content-Type' => 'application/rss+xml'])]);

    expect(fn () => app(FeedService::class)->checkBlog($blog))->toThrow(LogicException::class)
        ->and(BlogPost::count())->toBe(0)
        ->and(DB::table('jobs')->count())->toBe(0);
    Http::assertNothingSent();
});

test('can toggle blog active status', function () {
    $blog = Blog::create([
        'title' => 'Blog Ativo',
        'url' => 'https://ativo.com',
        'feed_url' => 'https://ativo.com/feed',
        'notify_email' => 'dev@ativo.com',
        'is_active' => true,
    ]);

    $response = $this->patch(route('blogs.toggle', $blog));
    $response->assertRedirect();

    expect($blog->fresh()->is_active)->toBeFalse();

    $this->patch(route('blogs.toggle', $blog));
    expect($blog->fresh()->is_active)->toBeTrue();
});

test('can destroy blog and associated posts', function () {
    $blog = Blog::create([
        'title' => 'Blog Temporário',
        'url' => 'https://temp.com',
        'feed_url' => 'https://temp.com/feed',
        'notify_email' => 'dev@temp.com',
        'is_active' => true,
    ]);

    $post = BlogPost::create([
        'blog_id' => $blog->id,
        'guid' => 'temp-1',
        'title' => 'Post Temp',
        'url' => 'https://temp.com/1',
    ]);

    $response = $this->delete(route('blogs.destroy', $blog));
    $response->assertRedirect();

    $this->assertDatabaseMissing('blogs', ['id' => $blog->id]);
    $this->assertDatabaseMissing('blog_posts', ['id' => $post->id]);
});

test('artisan blogs:check command executes successfully', function () use ($sampleRss) {
    Notification::fake();

    $blog = Blog::create([
        'title' => 'Tech Blog Exemplo',
        'url' => 'https://techblog.exemplo.com',
        'feed_url' => 'https://techblog.exemplo.com/feed.xml',
        'notify_email' => 'cli@exemplo.com',
        'is_active' => true,
    ]);

    Http::fake([
        'https://techblog.exemplo.com/feed.xml' => Http::response($sampleRss, 200, ['Content-Type' => 'application/rss+xml']),
    ]);

    $this->artisan('blogs:check')
        ->expectsOutputToContain('Iniciando verificação de 1 blog(s)...')
        ->expectsOutputToContain('Verificação concluída!')
        ->assertSuccessful();

    $this->assertDatabaseHas('blog_posts', [
        'blog_id' => $blog->id,
        'guid' => 'guid-12345',
    ]);
});

test('a failed first check remains a baseline and an existing subscription is rejected', function () use ($sampleRss) {
    $url = 'https://techblog.exemplo.com/feed.xml';
    Http::fake([$url => Http::sequence()
        ->push($sampleRss, 200, ['Content-Type' => 'application/rss+xml'])
        ->pushStatus(503)
        ->push($sampleRss)
        ->push($sampleRss, 200, ['Content-Type' => 'application/rss+xml'])]);
    $input = ['url' => $url, 'notify_email' => 'reader@example.com'];

    $this->post(route('blogs.store'), $input)->assertSessionHas('success');
    $blog = Blog::query()->sole();
    expect($blog->baselined_at)->toBeNull();
    $this->post(route('blogs.check', $blog))->assertSessionHas('success');
    expect($blog->refresh()->baselined_at)->not->toBeNull()
        ->and(DB::table('jobs')->count())->toBe(0);
    $this->post(route('blogs.store'), [...$input, 'url' => 'HTTPS://techblog.exemplo.com:443/feed.xml#latest'])
        ->assertSessionHasErrors(['url' => 'This feed is already subscribed for this email address.']);
    expect(Blog::count())->toBe(1);
});

test('undelivered alerts are reported without marking the post notified', function () {
    $blog = Blog::create([
        'title' => 'Blog',
        'url' => 'https://example.com',
        'feed_url' => 'https://example.com/feed',
        'notify_email' => 'reader@example.com',
        'is_active' => true,
    ]);
    $post = $blog->posts()->create(['guid' => 'new', 'title' => 'New post', 'url' => 'https://example.com/post', 'published_at' => now()]);
    $job = new NotifyBlogPost($post->id);
    $settings = Mockery::mock(MailSettings::class);
    $settings->shouldReceive('configure')->once()->andThrow(new RuntimeException('private provider response'));
    $exception = null;
    try {
        $job->handle($settings);
    } catch (RuntimeException $failure) {
        $exception = $failure;
    }
    expect($exception?->getMessage())->toBe('Article notification could not be delivered.');
    $job->failed($exception);
    expect($post->refresh()->notified_at)->toBeNull();
    $this->get('/')->assertInertia(fn (Assert $page) => $page
        ->where('blogs.0.failed_notifications_count', 1)
        ->where('blogs.0.latest_post.notification_error', 'Article notification could not be delivered.'));
    $blog->update(['is_active' => false]);
    Notification::fake();
    $job->handle($settings);
    Notification::assertNothingSent();
});

test('the check command fails when a subscribed feed is unavailable', function () {
    Blog::create([
        'title' => 'Blog',
        'url' => 'https://techblog.exemplo.com',
        'feed_url' => 'https://techblog.exemplo.com/feed.xml',
        'notify_email' => 'reader@example.com',
        'is_active' => true,
    ]);
    Http::fake(['https://techblog.exemplo.com/feed.xml' => Http::response('', 503)]);
    $this->artisan('blogs:check')->expectsOutputToContain('falhas: 1')->assertFailed();
});

test('discovers a relative feed against the redirected page URL', function () use ($sampleRss) {
    Http::preventStrayRequests();
    Http::fake([
        'https://techblog.exemplo.com/old' => Http::response('', 302, ['Location' => '/posts/index?lang=en']),
        'https://techblog.exemplo.com/posts/index?lang=en' => Http::response('<link rel="alternate" type="application/rss+xml" href="rss.xml">'),
        'https://techblog.exemplo.com/posts/rss.xml' => Http::response($sampleRss),
    ]);
    $this->post(route('blogs.store'), [
        'url' => 'https://techblog.exemplo.com/old',
        'notify_email' => 'reader@example.com',
    ])->assertSessionHas('success');
    expect(Blog::query()->sole()->feed_url)->toBe('https://techblog.exemplo.com/posts/rss.xml');
});

test('a scan started before baseline completion cannot queue an older article', function () use ($sampleRss) {
    $url = 'https://techblog.exemplo.com/feed.xml';
    $blog = Blog::create([
        'title' => 'Blog',
        'url' => 'https://techblog.exemplo.com',
        'feed_url' => $url,
        'notify_email' => 'reader@example.com',
        'is_active' => true,
    ]);
    $running = $blog->fresh();
    $checks = app(FeedService::class);
    Http::fake([$url => Http::sequence()->push($sampleRss)->push(str_replace('guid-12345', 'older-guid', $sampleRss))]);

    expect($checks->checkBlog($blog))->toBe(1)
        ->and($checks->checkBlog($running))->toBe(0)
        ->and(DB::table('jobs')->count())->toBe(0)
        ->and($blog->posts()->pluck('guid')->all())->toBe(['guid-12345']);
});

test('non-public feed URLs are rejected without making an HTTP request', function () {
    Http::fake();
    $this->post(route('blogs.store'), [
        'url' => 'http://127.0.0.1/feed',
        'notify_email' => 'reader@example.com',
    ])->assertSessionHasErrors('url');
    Http::assertNothingSent();
    expect(Blog::count())->toBe(0);
});

test('seed subscriptions use the owner email and stay silent', function () use ($sampleRss) {
    $this->app->instance(PublicArticleUrl::class, new class extends PublicArticleUrl
    {
        public function resolve(string $url): array
        {
            return ['host' => (string) parse_url($url, PHP_URL_HOST), 'port' => 443, 'addresses' => ['192.0.2.10']];
        }
    });
    Http::fake(['*' => Http::response($sampleRss)]);

    $this->seed();
    $this->seed();

    expect(Blog::count())->toBe(3)
        ->and(Blog::query()->distinct()->pluck('notify_email')->all())->toBe([User::query()->sole()->email])
        ->and(BlogPost::count())->toBe(3)
        ->and(DB::table('jobs')->count())->toBe(0);
});
