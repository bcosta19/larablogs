<?php

use App\Jobs\SendMailTest;
use App\Models\MailSetting;
use App\Models\User;
use App\Services\MailSettings;
use Illuminate\Database\Schema\Blueprint;
use Illuminate\Support\Facades\Auth;
use Illuminate\Support\Facades\DB;
use Illuminate\Support\Facades\Queue;
use Illuminate\Support\Facades\Schema;
use Inertia\Testing\AssertableInertia as Assert;

beforeEach(function () {
    $this->actingAs(User::factory()->create(['is_owner' => true]));
});

test('authenticated setup encrypts the key and does not expose it to the page', function () {
    $this->post('/settings/mail', [
        'provider' => 'resend',
        'api_key' => 'test-secret-key',
        'from_address' => 'reader@example.com',
    ])->assertRedirect();

    expect(DB::table('mail_settings')->value('api_key'))->not->toBe('test-secret-key');
    expect(MailSetting::first()->api_key)->toBe('test-secret-key');
    $this->get('/')->assertInertia(fn (Assert $page) => $page
        ->where('mailSettings.provider', 'resend')
        ->where('mailSettings.from_address', 'reader@example.com')
        ->missing('mailSettings.api_key'));

    app(MailSettings::class)->configure();
    expect(config('mail.default'))->toBe('larablogs_resend')
        ->and(config('mail.mailers.larablogs_resend.host'))->toBe('smtp.resend.com')
        ->and(config('mail.from.address'))->toBe('reader@example.com');
});

test('unauthenticated requests cannot change mail settings', function () {
    Auth::logout();
    $this->post('/settings/mail', [
        'provider' => 'resend', 'api_key' => 'test-secret-key', 'from_address' => 'reader@example.com',
    ])->assertRedirect('/login');
    expect(MailSetting::count())->toBe(0);
});

test('invalid input never flashes the api key', function () {
    $this->post('/settings/mail', ['provider' => 'resend', 'api_key' => 'test-secret-key', 'from_address' => 'invalid'])
        ->assertSessionHasErrorsIn('mailSettings', ['from_address' => 'mail.invalid_from'])
        ->assertSessionMissing('_old_input.api_key');
});

test('invalid test requests report translated keys in the test error bag', function () {
    $this->post('/settings/mail/test', ['recipient' => 'invalid', 'locale' => 'xx'])
        ->assertSessionHasErrorsIn('mailTest', ['recipient' => 'mail.invalid_recipient', 'locale']);
    expect(DB::table('mail_test_results')->count())->toBe(0);
});

test('only the owner can change mail settings or queue a test', function () {
    $this->actingAs(User::factory()->create(['is_owner' => false]));

    $this->post('/settings/mail', ['provider' => 'resend', 'api_key' => 'test-secret-key', 'from_address' => 'reader@example.com'])->assertForbidden();
    $this->post('/settings/mail/test', ['recipient' => 'recipient@example.com'])->assertForbidden();
    expect(MailSetting::count())->toBe(0);
});

test('a saved configuration queues a test for the specified recipient', function () {
    MailSetting::create(['provider' => 'resend', 'api_key' => 'test-secret-key', 'from_address' => 'onboarding@resend.dev']);
    Queue::fake();

    $this->post('/settings/mail/test', ['recipient' => 'recipient@example.com'])
        ->assertSessionHas('mail_test_id');

    Queue::assertPushed(SendMailTest::class, fn (SendMailTest $job) => $job->recipient === 'recipient@example.com' && $job->connection === 'database');
});

test('a test is not queued when the queue uses another database connection', function () {
    MailSetting::create(['provider' => 'resend', 'api_key' => 'test-secret-key', 'from_address' => 'onboarding@resend.dev']);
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

    $this->post('/settings/mail/test', ['recipient' => 'recipient@example.com'])
        ->assertSessionHasErrorsIn('mailTest', ['recipient' => 'mail.queue_error']);
    expect(DB::table('mail_test_results')->count())->toBe(0)
        ->and(DB::table('jobs')->count())->toBe(0);
});

test('the queued test sends and sanitizes failures', function () {
    $service = Mockery::mock(MailSettings::class);
    $service->shouldReceive('sendTest')->once()->with('recipient@example.com', 'en');
    (new SendMailTest('recipient@example.com', 'test-id'))->handle($service);

    $service = Mockery::mock(MailSettings::class);
    $service->shouldReceive('sendTest')->once()->andThrow(new RuntimeException('test-secret-key'));
    expect(fn () => (new SendMailTest('recipient@example.com', 'test-id'))->handle($service))
        ->toThrow(RuntimeException::class, 'Falha ao enviar o e-mail de teste.');
});

test('a retried test that was already sent does not send again', function () {
    DB::table('mail_test_results')->insert(['id' => 'sent-result', 'status' => 'sent', 'created_at' => now(), 'updated_at' => now()]);
    $service = Mockery::mock(MailSettings::class);
    $service->shouldNotReceive('sendTest');

    (new SendMailTest('recipient@example.com', 'sent-result'))->handle($service);

    expect(DB::table('mail_test_results')->value('status'))->toBe('sent');
});

test('test email requires a saved configuration and an authenticated owner', function () {
    $this->post('/settings/mail/test', ['recipient' => 'recipient@example.com'])
        ->assertSessionHasErrorsIn('mailTest', ['recipient']);
    Auth::logout();
    $this->post('/settings/mail/test', ['recipient' => 'recipient@example.com'])->assertRedirect('/login');
});

test('database worker processes the encrypted queued test', function () {
    MailSetting::create(['provider' => 'resend', 'api_key' => 'test-secret-key', 'from_address' => 'onboarding@resend.dev']);
    $service = Mockery::mock(MailSettings::class);
    $service->shouldReceive('sendTest')->once()->with('recipient@example.com', 'en');
    $this->app->instance(MailSettings::class, $service);

    $this->post('/settings/mail/test', ['recipient' => 'recipient@example.com'])->assertSessionHas('mail_test_id');
    $payload = DB::table('jobs')->value('payload');
    expect($payload)->not->toContain('recipient@example.com')->not->toContain('test-secret-key');
    $this->artisan('queue:work', ['connection' => 'database', '--once' => true, '--sleep' => 0])->assertExitCode(0);
    expect(DB::table('jobs')->count())->toBe(0)
        ->and(DB::table('mail_test_results')->value('status'))->toBe('sent');
});

test('test status requires authentication and reports worker results', function () {
    DB::table('mail_test_results')->insert(['id' => 'test-result', 'status' => 'pending', 'created_at' => now(), 'updated_at' => now()]);
    $this->getJson('/settings/mail/test/test-result')->assertOk()->assertJson(['status' => 'pending']);
    (new SendMailTest('recipient@example.com', 'test-result'))->failed(null);
    $this->getJson('/settings/mail/test/test-result')->assertOk()->assertJson(['status' => 'failed']);
    Auth::logout();
    $this->getJson('/settings/mail/test/test-result')->assertUnauthorized();
});

test('test request queues the selected language', function () {
    MailSetting::create(['provider' => 'resend', 'api_key' => 'test-secret-key', 'from_address' => 'onboarding@resend.dev']);
    Queue::fake();
    $this->post('/settings/mail/test', ['recipient' => 'recipient@example.com', 'locale' => 'en'])->assertSessionHas('mail_test_id');
    Queue::assertPushed(SendMailTest::class, fn (SendMailTest $job) => $job->locale === 'en');
});
