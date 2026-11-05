<?php
/**
 * Plugin Name: Server Panel sign-in
 * Description: One-time sign-in links from the server panel. Managed by the panel; do not edit.
 */

defined('ABSPATH') || exit;

add_action('init', function () {
	if (!isset($_GET['skpanel_login']) || !is_string($_GET['skpanel_login'])) {
		return;
	}
	nocache_headers();
	$data = get_option('skpanel_login');
	// Any attempt uses the link up, so it cannot be guessed.
	delete_option('skpanel_login');
	$token = (string) wp_unslash($_GET['skpanel_login']);
	if (!is_array($data) || empty($data['hash']) || empty($data['user']) || time() > (int) $data['expires']
		|| !hash_equals((string) $data['hash'], hash('sha256', $token))) {
		wp_die('This sign-in link is not valid or has expired. Create a new one in the server panel.', 'Sign-in link expired', array('response' => 403));
	}
	$user = get_user_by('id', (int) $data['user']);
	if (!$user) {
		wp_die('The account for this sign-in link no longer exists.', 'Sign-in failed', array('response' => 403));
	}
	wp_set_current_user($user->ID);
	wp_set_auth_cookie($user->ID, false, is_ssl());
	do_action('wp_login', $user->user_login, $user);
	wp_safe_redirect(admin_url());
	exit;
}, 1);
